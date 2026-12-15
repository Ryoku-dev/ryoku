#!/usr/bin/env bash
# A private PipeWire graph drives the portal socket contract without a live display.
set -euo pipefail
if [[ ${1:-} != private ]]; then
    exec dbus-run-session -- bash "$0" private
fi
tmp=$(mktemp -d)
trap 'kill ${wp:-} ${pw:-} 2>/dev/null || :; rm -rf "$tmp"' EXIT
dir=$(dirname "$0")
"$dir/build.sh" "$tmp/stream"
if [[ -n ${HUB_TEST_RENDER_NODE:-} ]]; then
    # shellcheck disable=SC2046
    cc "$dir/dma-test.c" $(pkg-config --cflags --libs gbm libdrm libpipewire-0.3) -o "$tmp/dma-test"
fi
cd "$tmp"
export HOME=$tmp XDG_RUNTIME_DIR=$tmp PIPEWIRE_RUNTIME_DIR=$tmp XDG_CONFIG_HOME=$tmp/config
export XDG_DATA_HOME=$tmp/data XDG_STATE_HOME=$tmp/state XDG_CACHE_HOME=$tmp/cache
unset PIPEWIRE_REMOTE PIPEWIRE_CONFIG_DIR PIPEWIRE_CONFIG_NAME WIREPLUMBER_CONFIG_DIR
mkdir -p config/{pipewire/pipewire.conf.d,wireplumber/wireplumber.conf.d}
cat >config/pipewire/pipewire.conf.d/source.conf <<'EOF'
context.spa-libs = { videotestsrc = videotestsrc/libspa-videotestsrc }
context.objects = [ { factory = spa-node-factory args = { factory.name = videotestsrc node.name = testvideo media.class = Video/Source } } ]
EOF
cat >config/wireplumber/wireplumber.conf.d/isolated.conf <<'EOF'
wireplumber.profiles = { main = {
    monitor.alsa = disabled, monitor.bluez = disabled, monitor.bluez-midi = disabled,
    monitor.v4l2 = disabled, monitor.libcamera = disabled
} }
EOF
pipewire >/dev/null 2>&1 &
pw=$!
for _ in {1..100}; do [[ -S pipewire-0 ]] && break; sleep .05; done
GIO_USE_VFS=local wireplumber >/dev/null 2>&1 &
wp=$!
timeout 15 python3 - <<'PY'
import json, os, re, socket, struct, subprocess
nodes = json.loads(subprocess.check_output(['pw-dump']))
node = next(str(n['id']) for n in nodes if n.get('info',{}).get('props',{}).get('node.name') == 'testvideo')
assert subprocess.call(['./stream',node,'1280','30']) == 2
# An expired portal node must never switch to the default video source.
with socket.socket(socket.AF_UNIX) as remote:
    remote.connect('pipewire-0')
    assert remote.fileno() == 3
    expired = subprocess.run(['./stream','4294967294','1280','30'], pass_fds=(3,), capture_output=True, timeout=3)
    assert expired.returncode != 0 and not expired.stdout
for width, fps in [(1280,30), (1920,60)]:
    with socket.socket(socket.AF_UNIX) as remote:
        remote.connect('pipewire-0')
        assert remote.fileno() == 3
        p = subprocess.Popen(['./stream',node,str(width),str(fps)], pass_fds=(3,), stdout=subprocess.PIPE)
        packets = bytearray()
        try:
            for i in range(fps+1):
                w, h, length = struct.unpack('>HHI',p.stdout.read(8))
                assert (w,h) == (width,width*9//16) and 0 < length <= 4*1024**2
                packet = p.stdout.read(length)
                assert len(packet) == length
                if i % fps == 0:
                    nals = [n[0] & 31 for n in re.split(b'\x00\x00\x01',packet) if n]
                    assert nals.index(7) < nals.index(8) < nals.index(5)
                packets.extend(packet)
        finally:
            p.terminate()
            p.wait()
    output = subprocess.check_output(['ffprobe','-v','error','-count_frames','-select_streams','v',
        '-show_entries','stream=nb_read_frames,codec_name,pix_fmt','-of','json','-f','h264','-'], input=packets)
    info = json.loads(output)['streams'][0]
    assert info == {'codec_name':'h264','pix_fmt':'yuv420p','nb_read_frames':str(fps+1)}, info
    print('Decoded',fps+1,'frames at',w,'x',h)

if render := os.getenv("HUB_TEST_RENDER_NODE"):
    for mode in ["single","many"]:
        with socket.socket(socket.AF_UNIX) as remote:
            remote.connect("pipewire-0")
            assert remote.fileno() == 3
            source = subprocess.Popen(["./dma-test",render,mode],stdout=subprocess.PIPE)
            try:
                node = source.stdout.readline().strip()
                assert node.isdigit()
                p = subprocess.Popen(["./stream",node,"1280","30"], pass_fds=(3,), stdout=subprocess.PIPE)
                try:
                    w, h, length = struct.unpack(">HHI",p.stdout.read(8))
                    assert (w,h) == (1280,720)
                    packet = p.stdout.read(length)
                finally:
                    p.terminate()
                    p.wait()
            finally:
                source.terminate()
                source.wait()
                source.stdout.close()
        frame = subprocess.check_output(["ffmpeg","-v","error","-f","h264","-i","-",
            "-f","rawvideo","-pix_fmt","rgb24","-"], input=packet)
        assert frame[0] > 230 and frame[1] < 20 and frame[3002] > 230
        print("Decoded linear DMA-BUF with",mode,"modifier negotiation")
PY
