// ryogami-live (PoC): a sub-100MB live video wallpaper.
//
// It decodes a clip with libav onto a wlr-layer-shell BACKGROUND surface and
// lets wp_viewport upscale a small (<=CAP_W wide) buffer to the whole output.
// With VA-API a frame that fills the screen never leaves the GPU: the video
// engine converts it to RGB and the compositor samples it as a dmabuf. Otherwise
// swscale paints it into wl_shm. Neither path creates an EGL/GL context, so RSS
// stays in the swww/awww class.
//
// Usage: livewall <video-file> [cap_width] [fit] [output_name]
#define _GNU_SOURCE
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <errno.h>
#include <time.h>
#include <poll.h>
#include <unistd.h>
#include <sys/mman.h>
#include <wayland-client.h>
#include "wlr-layer-shell-client-protocol.h"
#include "viewporter-client-protocol.h"
#include "linux-dmabuf-v1-client-protocol.h"
#include <libavformat/avformat.h>
#include <libavcodec/avcodec.h>
#include <libswscale/swscale.h>
#include <libavutil/hwcontext.h>
#include <libavutil/hwcontext_drm.h>
#include <libavutil/hwcontext_vaapi.h>
#include <libavutil/pixdesc.h>
#include <va/va_vpp.h>

#define NBUF 3

static struct wl_display *dpy;
static struct wl_compositor *comp;
static struct wl_shm *shm;
static struct zwlr_layer_shell_v1 *layer_shell;
static struct wp_viewporter *viewporter;
static struct zwp_linux_dmabuf_v1 *dmabuf;

static struct wl_surface *surface;
static struct zwlr_layer_surface_v1 *layer_surface;
static struct wp_viewport *viewport;

static int screen_w = 0, screen_h = 0; // logical output size (from configure)
static int configured = 0;
static int running = 1;

struct buffer {
	struct wl_buffer *wl_buf;
	void *data;
	size_t size;
	AVFrame *surface; // the VA-API surface behind a dmabuf buffer, NULL for shm
	int busy;
};
// The shm pool and the dmabuf one. Falling back to shm never reuses a dmabuf
// record: the compositor may still hold its buffer and release it later.
static struct buffer bufs[NBUF], gpu_bufs[NBUF];
static int render_w, render_h, stride;

// ---- dmabuf formats ----
// VA-API's rgb0 is DRM XBGR8888. Compositors may refuse the decoder's own NV12
// and the Intel driver refuses to export bgr0, so this is the one format in play.
#define DRM_XBGR8888 0x34324258u
// DRM_FORMAT_MOD_INVALID, "layout unspecified": only the GPU that made the buffer
// can read it, so it never counts as shared and such surfaces go through shm.
#define DRM_MOD_INVALID 0x00ffffffffffffffull
#define MAX_MODS 64
static uint64_t mods[MAX_MODS]; // modifiers the compositor takes for it
static int n_mods;
static void dmabuf_format(void *d, struct zwp_linux_dmabuf_v1 *z, uint32_t f) { (void)d;(void)z;(void)f; }
static void dmabuf_modifier(void *d, struct zwp_linux_dmabuf_v1 *z, uint32_t f, uint32_t hi, uint32_t lo) {
	(void)d;(void)z;
	uint64_t mod = (uint64_t)hi << 32 | lo;
	if (f == DRM_XBGR8888 && mod != DRM_MOD_INVALID && n_mods < MAX_MODS) mods[n_mods++] = mod;
}
static const struct zwp_linux_dmabuf_v1_listener dmabuf_listener = { dmabuf_format, dmabuf_modifier };

// ---- hardware decode ----
// hw_pix is the pixel format the chosen hw decoder returns (a GPU surface);
// get_hw_format asks libav to use it when the codec offers it, and picks a
// software format otherwise so decode still succeeds without acceleration.
static enum AVPixelFormat hw_pix = AV_PIX_FMT_NONE;
static enum AVPixelFormat get_hw_format(AVCodecContext *ctx, const enum AVPixelFormat *fmts) {
	(void)ctx;
	for (const enum AVPixelFormat *p = fmts; *p != AV_PIX_FMT_NONE; p++)
		if (*p == hw_pix) return *p;
	for (const enum AVPixelFormat *p = fmts; *p != AV_PIX_FMT_NONE; p++) {
		const AVPixFmtDescriptor *d = av_pix_fmt_desc_get(*p);
		if (d && !(d->flags & AV_PIX_FMT_FLAG_HWACCEL)) return *p;
	}
	return fmts[0];
}

// VA-API (Intel/AMD, and NVIDIA via nvidia-vaapi-driver), then NVDEC (CUDA) and
// VDPAU for NVIDIA, then DRM. Never the experimental/heavy Vulkan path.
static const enum AVHWDeviceType hw_try[] = {
	AV_HWDEVICE_TYPE_VAAPI, AV_HWDEVICE_TYPE_CUDA,
	AV_HWDEVICE_TYPE_VDPAU, AV_HWDEVICE_TYPE_DRM,
};

#define HW_TRIES (sizeof(hw_try) / sizeof(*hw_try))

static enum AVPixelFormat hw_format(const AVCodec *codec, enum AVHWDeviceType type) {
	for (int i = 0; ; i++) {
		const AVCodecHWConfig *cfg = avcodec_get_hw_config(codec, i);
		if (!cfg) return AV_PIX_FMT_NONE;
		if ((cfg->methods & AV_CODEC_HW_CONFIG_METHOD_HW_DEVICE_CTX) && cfg->device_type == type)
			return cfg->pix_fmt;
	}
}

static int has_hw(const AVCodec *codec) {
	for (size_t t = 0; t < sizeof(hw_try) / sizeof(*hw_try); t++)
		if (hw_format(codec, hw_try[t]) != AV_PIX_FMT_NONE) return 1;
	return 0;
}

// av_find_best_stream prefers libdav1d for AV1, which cannot use the GPU; only
// FFmpeg's own decoder can. Returns codec itself when there is nothing better.
static const AVCodec *hw_decoder(const AVCodec *codec) {
	if (has_hw(codec)) return codec;
	void *it = NULL;
	const AVCodec *c;
	while ((c = av_codec_iterate(&it)))
		if (c->id == codec->id && av_codec_is_decoder(c) &&
		    !(c->capabilities & AV_CODEC_CAP_EXPERIMENTAL) && has_hw(c))
			return c;
	return codec;
}

// The first accelerator from `from` that this codec and machine can create wins;
// with none left, decode stays in software. *used is its index in hw_try.
static AVCodecContext *open_decoder(const AVCodec *codec, const AVCodecParameters *par,
                                    size_t from, size_t *used) {
	AVCodecContext *dec = avcodec_alloc_context3(codec);
	if (!dec) return NULL;
	avcodec_parameters_to_context(dec, par);
	dec->thread_count = 2; // cheap parallelism, bounded so RAM stays low
	hw_pix = AV_PIX_FMT_NONE;
	*used = HW_TRIES;
	for (size_t t = from; t < HW_TRIES; t++) {
		enum AVPixelFormat pf = hw_format(codec, hw_try[t]);
		if (pf == AV_PIX_FMT_NONE) continue;
		AVBufferRef *dev = NULL;
		if (av_hwdevice_ctx_create(&dev, hw_try[t], NULL, NULL, 0) < 0) continue;
		hw_pix = pf;
		*used = t;
		dec->hw_device_ctx = dev;
		dec->get_format = get_hw_format;
		fprintf(stderr, "livewall: hw decode via %s\n", av_hwdevice_get_type_name(hw_try[t]));
		break;
	}
	if (avcodec_open2(dec, codec, NULL) < 0) avcodec_free_context(&dec);
	return dec;
}

// A decoder with no software path of its own fails at the first frame on a GPU
// that cannot take the stream, so try one before committing, then rewind.
static int decodes_on_hw(AVFormatContext *fmt, int vid, AVCodecContext *dec) {
	AVPacket *pkt = av_packet_alloc();
	AVFrame *frame = av_frame_alloc();
	int ok = 0, sent = 0;
	while (pkt && frame && !ok && sent < 32 && av_read_frame(fmt, pkt) >= 0) {
		if (pkt->stream_index != vid) { av_packet_unref(pkt); continue; }
		int rs = avcodec_send_packet(dec, pkt);
		av_packet_unref(pkt);
		if (rs < 0) break;
		sent++;
		if (avcodec_receive_frame(dec, frame) == 0) ok = frame->format == hw_pix;
	}
	av_frame_free(&frame);
	av_packet_free(&pkt);
	av_seek_frame(fmt, vid, 0, AVSEEK_FLAG_BACKWARD);
	avcodec_flush_buffers(dec);
	return ok;
}

// ---- outputs (per-monitor binding) ----
// Track every wl_output and its connector name (wl_output v4 `name` event) so a
// per-output wallpaper can bind its surface to the requested monitor. An empty
// name keeps the NULL-output default (the compositor's primary).
#define MAX_OUTPUTS 16
struct output { struct wl_output *wl; uint32_t global; char name[64]; };
static struct output outputs[MAX_OUTPUTS]; // a slot with wl == NULL is free
static int outputs_unnamed; // the compositor predates the `name` event

static void out_geometry(void *d, struct wl_output *o, int32_t x, int32_t y,
                         int32_t pw, int32_t ph, int32_t sp, const char *make,
                         const char *model, int32_t tr) {
	(void)d;(void)o;(void)x;(void)y;(void)pw;(void)ph;(void)sp;(void)make;(void)model;(void)tr;
}
static void out_mode(void *d, struct wl_output *o, uint32_t f, int32_t w, int32_t h, int32_t r) {
	(void)d;(void)o;(void)f;(void)w;(void)h;(void)r;
}
static void out_done(void *d, struct wl_output *o) { (void)d;(void)o; }
static void out_scale(void *d, struct wl_output *o, int32_t s) { (void)d;(void)o;(void)s; }
static void out_name(void *d, struct wl_output *o, const char *name) {
	(void)o;
	struct output *e = d;
	snprintf(e->name, sizeof e->name, "%s", name);
}
static void out_description(void *d, struct wl_output *o, const char *desc) { (void)d;(void)o;(void)desc; }
static const struct wl_output_listener out_listener = {
	out_geometry, out_mode, out_done, out_scale, out_name, out_description,
};
static struct wl_output *find_output(const char *name) {
	for (int i = 0; i < MAX_OUTPUTS; i++)
		if (outputs[i].wl && !strcmp(outputs[i].name, name)) return outputs[i].wl;
	return NULL;
}

// ---- registry ----
static void reg_global(void *d, struct wl_registry *r, uint32_t name,
                       const char *iface, uint32_t ver) {
	(void)d;
	if (!strcmp(iface, wl_compositor_interface.name))
		comp = wl_registry_bind(r, name, &wl_compositor_interface, 4);
	else if (!strcmp(iface, wl_shm_interface.name))
		shm = wl_registry_bind(r, name, &wl_shm_interface, 1);
	else if (!strcmp(iface, zwp_linux_dmabuf_v1_interface.name) && ver >= 3) {
		// v3 lists its modifiers as plain events; v4 replaced them with a table.
		dmabuf = wl_registry_bind(r, name, &zwp_linux_dmabuf_v1_interface, 3);
		zwp_linux_dmabuf_v1_add_listener(dmabuf, &dmabuf_listener, NULL);
	} else if (!strcmp(iface, zwlr_layer_shell_v1_interface.name))
		layer_shell = wl_registry_bind(r, name, &zwlr_layer_shell_v1_interface, 1);
	else if (!strcmp(iface, wp_viewporter_interface.name))
		viewporter = wl_registry_bind(r, name, &wp_viewporter_interface, 1);
	else if (!strcmp(iface, wl_output_interface.name)) {
		uint32_t v = ver < 4 ? ver : 4; // v4 carries the `name` event
		if (v < 4) outputs_unnamed = 1;
		struct output *e = outputs;
		while (e < outputs + MAX_OUTPUTS && e->wl) e++;
		if (e == outputs + MAX_OUTPUTS) return;
		e->global = name;
		e->name[0] = '\0';
		e->wl = wl_registry_bind(r, name, &wl_output_interface, v);
		wl_output_add_listener(e->wl, &out_listener, e);
	}
}
static void reg_remove(void *d, struct wl_registry *r, uint32_t name) {
	(void)d;(void)r;
	for (int i = 0; i < MAX_OUTPUTS; i++)
		if (outputs[i].wl && outputs[i].global == name) {
			wl_output_destroy(outputs[i].wl);
			outputs[i].wl = NULL;
		}
}
static const struct wl_registry_listener reg_listener = { reg_global, reg_remove };

// ---- layer surface ----
static void ls_configure(void *d, struct zwlr_layer_surface_v1 *ls,
                         uint32_t serial, uint32_t w, uint32_t h) {
	(void)d;
	zwlr_layer_surface_v1_ack_configure(ls, serial);
	if (w) screen_w = w;
	if (h) screen_h = h;
	configured = 1;
}
static void ls_closed(void *d, struct zwlr_layer_surface_v1 *ls) { (void)d;(void)ls; running = 0; }
static const struct zwlr_layer_surface_v1_listener ls_listener = { ls_configure, ls_closed };

// ---- buffer release ----
static void buf_release(void *d, struct wl_buffer *wl_buf) {
	(void)wl_buf;
	struct buffer *b = d;
	b->busy = 0;
}
static const struct wl_buffer_listener buf_listener = { buf_release };

// ---- frame callback (visibility-gated pacing) ----
// Armed on every commit; the compositor fires it once it has shown the frame,
// and never while the surface is occluded (behind a fullscreen window). The
// render loop waits on it before drawing the next frame, so the decoder idles
// while hidden and repaints immediately on reveal, instead of free-running
// against an unseen surface and leaving a stale or black frame behind.
static int frame_pending = 0;
static void frame_done(void *d, struct wl_callback *cb, uint32_t t) {
	(void)d; (void)t;
	wl_callback_destroy(cb);
	frame_pending = 0;
}
static const struct wl_callback_listener frame_listener = { frame_done };

static int alloc_buffers(void) {
	stride = render_w * 4;
	size_t bsize = (size_t)stride * render_h;
	size_t total = bsize * NBUF;
	int fd = memfd_create("livewall", MFD_CLOEXEC);
	if (fd < 0) { perror("memfd_create"); return -1; }
	if (ftruncate(fd, total) < 0) { perror("ftruncate"); close(fd); return -1; }
	void *base = mmap(NULL, total, PROT_READ | PROT_WRITE, MAP_SHARED, fd, 0);
	if (base == MAP_FAILED) { perror("mmap"); close(fd); return -1; }
	struct wl_shm_pool *pool = wl_shm_create_pool(shm, fd, total);
	for (int i = 0; i < NBUF; i++) {
		bufs[i].wl_buf = wl_shm_pool_create_buffer(pool, i * bsize, render_w, render_h,
		                                           stride, WL_SHM_FORMAT_XRGB8888);
		bufs[i].data = (char *)base + i * bsize;
		bufs[i].size = bsize;
		bufs[i].busy = 0;
		wl_buffer_add_listener(bufs[i].wl_buf, &buf_listener, &bufs[i]);
	}
	wl_shm_pool_destroy(pool);
	close(fd);
	return 0;
}

// ---- GPU frames ----
// A fixed pool of RGB surfaces, each exported once as a dmabuf wl_buffer. The
// video engine converts and scales every decoded frame into a free one.
static VADisplay va_dpy;
static VAConfigID va_config = VA_INVALID_ID;
static VAContextID va_context = VA_INVALID_ID;

static int64_t now_ns(void);
static int import_pending; // neither `created` nor `failed` has arrived yet
static void params_created(void *d, struct zwp_linux_buffer_params_v1 *p, struct wl_buffer *wl_buf) {
	(void)p;
	import_pending = 0;
	struct buffer *b = d;
	b->wl_buf = wl_buf;
	wl_buffer_add_listener(wl_buf, &buf_listener, b);
}
static void params_failed(void *d, struct zwp_linux_buffer_params_v1 *p) { (void)d;(void)p; import_pending = 0; }
static const struct zwp_linux_buffer_params_v1_listener params_listener = { params_created, params_failed };

// gpu_free leaves alone a buffer the compositor still holds. After a switch to
// shm that path calls it every frame, so the buffer goes once its release has
// arrived; if none ever comes it stays until exit and nothing waits.
static void gpu_free(void) {
	if (va_context != VA_INVALID_ID) vaDestroyContext(va_dpy, va_context);
	if (va_config != VA_INVALID_ID) vaDestroyConfig(va_dpy, va_config);
	va_context = va_config = VA_INVALID_ID;
	for (int i = 0; i < NBUF; i++) {
		if (gpu_bufs[i].busy) continue;
		if (gpu_bufs[i].wl_buf) wl_buffer_destroy(gpu_bufs[i].wl_buf);
		gpu_bufs[i].wl_buf = NULL;
		av_frame_free(&gpu_bufs[i].surface);
	}
}

// share_surface offers one pool surface to the compositor. `create`, unlike
// create_immed, makes a refusal (a second GPU, say) an event, not a fatal error.
static int share_surface(struct buffer *b) {
	AVFrame *map = av_frame_alloc();
	if (!map) return -1;
	map->format = AV_PIX_FMT_DRM_PRIME;
	if (av_hwframe_map(map, b->surface, AV_HWFRAME_MAP_READ) < 0) { av_frame_free(&map); return -1; }
	const AVDRMFrameDescriptor *desc = (const AVDRMFrameDescriptor *)map->data[0];
	uint64_t mod = desc->objects[0].format_modifier;
	int known = 0;
	for (int i = 0; i < n_mods; i++) known |= mods[i] == mod;
	if (known && desc->nb_layers == 1) {
		struct zwp_linux_buffer_params_v1 *params = zwp_linux_dmabuf_v1_create_params(dmabuf);
		zwp_linux_buffer_params_v1_add_listener(params, &params_listener, b);
		for (int i = 0; i < desc->layers[0].nb_planes; i++) {
			const AVDRMPlaneDescriptor *pl = &desc->layers[0].planes[i];
			zwp_linux_buffer_params_v1_add(params, desc->objects[pl->object_index].fd, i,
				pl->offset, pl->pitch, mod >> 32, mod & 0xffffffff);
		}
		zwp_linux_buffer_params_v1_create(params, render_w, render_h, DRM_XBGR8888, 0);
		// An import may finish after a sync reply, so a roundtrip is not enough.
		// No answer in a second counts as a refusal: shm still starts.
		import_pending = 1;
		int64_t until = now_ns() + 1000000000LL;
		struct pollfd pfd = { wl_display_get_fd(dpy), POLLIN, 0 };
		while (import_pending && wl_display_flush(dpy) >= 0) {
			int ms = (int)((until - now_ns()) / 1000000LL);
			if (ms <= 0 || poll(&pfd, 1, ms) <= 0 || wl_display_dispatch(dpy) < 0) break;
		}
		zwp_linux_buffer_params_v1_destroy(params);
	}
	av_frame_free(&map);
	return b->wl_buf ? 0 : -1;
}

static int gpu_init(const AVFrame *frame) {
	if (!dmabuf || !n_mods) return -1; // the modifiers came before the configure
	AVBufferRef *dev = ((AVHWFramesContext *)frame->hw_frames_ctx->data)->device_ref;
	va_dpy = ((AVVAAPIDeviceContext *)((AVHWDeviceContext *)dev->data)->hwctx)->display;
	AVBufferRef *pool = av_hwframe_ctx_alloc(dev);
	if (!pool) return -1;
	AVHWFramesContext *fc = (AVHWFramesContext *)pool->data;
	fc->format = AV_PIX_FMT_VAAPI;
	fc->sw_format = AV_PIX_FMT_RGB0;
	fc->width = render_w;
	fc->height = render_h;
	fc->initial_pool_size = NBUF;
	int ok = av_hwframe_ctx_init(pool) >= 0;
	if (ok) {
		AVVAAPIFramesContext *va = fc->hwctx;
		ok = vaCreateConfig(va_dpy, VAProfileNone, VAEntrypointVideoProc, NULL, 0, &va_config) == VA_STATUS_SUCCESS &&
		     vaCreateContext(va_dpy, va_config, render_w, render_h, VA_PROGRESSIVE,
		                     va->surface_ids, va->nb_surfaces, &va_context) == VA_STATUS_SUCCESS;
	}
	for (int i = 0; ok && i < NBUF; i++) {
		gpu_bufs[i].surface = av_frame_alloc();
		ok = gpu_bufs[i].surface && av_hwframe_get_buffer(pool, gpu_bufs[i].surface, 0) >= 0 &&
		     share_surface(&gpu_bufs[i]) == 0;
	}
	av_buffer_unref(&pool);
	if (!ok) gpu_free();
	return ok ? 0 : -1;
}

// gpu_convert returns once the surface is finished: the compositor may sample
// it the moment it is attached. Colours follow swscale's defaults (BT.601, video
// range, whatever the clip's tags say), so both paths show the same picture. The
// output names BT.601 too: RGB has no matrix, but Mesa converts primaries when
// the two standards differ, which swscale never does.
static int gpu_convert(const AVFrame *src, const AVFrame *dst) {
	VASurfaceID in = (VASurfaceID)(uintptr_t)src->data[3], out = (VASurfaceID)(uintptr_t)dst->data[3];
	VARectangle from = { src->crop_left, src->crop_top,
		src->width - src->crop_left - src->crop_right, src->height - src->crop_top - src->crop_bottom };
	VAProcPipelineParameterBuffer p = {
		.surface = in,
		.surface_region = &from,
		.surface_color_standard = VAProcColorStandardBT601,
		.output_color_standard = VAProcColorStandardBT601,
	};
	p.input_color_properties.color_range = VA_SOURCE_RANGE_REDUCED;
	p.output_color_properties.color_range = VA_SOURCE_RANGE_FULL;

	VABufferID params;
	if (vaCreateBuffer(va_dpy, va_context, VAProcPipelineParameterBufferType, sizeof p, 1, &p, &params) != VA_STATUS_SUCCESS)
		return -1;
	int ok = vaBeginPicture(va_dpy, va_context, out) == VA_STATUS_SUCCESS;
	if (ok) {
		ok = vaRenderPicture(va_dpy, va_context, &params, 1) == VA_STATUS_SUCCESS;
		ok = vaEndPicture(va_dpy, va_context) == VA_STATUS_SUCCESS && ok;
	}
	vaDestroyBuffer(va_dpy, params);
	return ok && vaSyncSurface(va_dpy, out) == VA_STATUS_SUCCESS ? 0 : -1;
}

static struct buffer *free_buffer(struct buffer *pool) {
	for (int i = 0; i < NBUF; i++)
		if (!pool[i].busy) return &pool[i];
	return NULL;
}

static int64_t now_ns(void) {
	struct timespec ts; clock_gettime(CLOCK_MONOTONIC, &ts);
	return (int64_t)ts.tv_sec * 1000000000LL + ts.tv_nsec;
}

// pump the wayland fd until deadline so wl_buffer.release events arrive
static void pump_until(int64_t deadline) {
	int fd = wl_display_get_fd(dpy);
	while (running) {
		wl_display_flush(dpy);
		int64_t left = deadline - now_ns();
		if (left <= 0) break;
		struct pollfd pfd = { fd, POLLIN, 0 };
		int t = (int)(left / 1000000LL);
		int r = poll(&pfd, 1, t > 0 ? t : 0);
		if (r > 0 && (pfd.revents & POLLIN)) {
			if (wl_display_dispatch(dpy) < 0) { running = 0; return; }
		} else break;
	}
	// drain anything already queued
	wl_display_dispatch_pending(dpy);
}

int main(int argc, char **argv) {
	if (argc < 2) { fprintf(stderr, "usage: %s <video> [cap_width] [fit] [output_name]\n", argv[0]); return 2; }
	const char *path = argv[1];
	int cap_w = argc > 2 ? atoi(argv[2]) : 1280;
	if (cap_w < 64) cap_w = 1280;
	// fill (cover, default) crops the frame to the screen aspect; fit
	// letterboxes it whole. ryoku-shell passes the ryowalls Fit knob as argv[3].
	int fit = (argc > 3 && strcmp(argv[3], "fit") == 0);
	// argv[4]: bind to this connector (per-output wallpaper). Empty/absent binds
	// NULL (the compositor's primary), today's single-monitor behaviour.
	const char *want = (argc > 4 && argv[4][0]) ? argv[4] : NULL;

	dpy = wl_display_connect(NULL);
	if (!dpy) { fprintf(stderr, "no wayland display\n"); return 1; }
	struct wl_registry *reg = wl_display_get_registry(dpy);
	wl_registry_add_listener(reg, &reg_listener, NULL);
	wl_display_roundtrip(dpy);
	if (!comp || !shm || !layer_shell || !viewporter) {
		fprintf(stderr, "missing globals (compositor=%p shm=%p layer_shell=%p viewporter=%p)\n",
		        (void*)comp,(void*)shm,(void*)layer_shell,(void*)viewporter);
		return 1;
	}

	// The `name` events arrive after the bind: a second roundtrip.
	wl_display_roundtrip(dpy);
	// An unplugged monitor closes its player and the daemon starts another. Wait
	// here for the monitor to return: falling back to the primary stacked every
	// orphan on the one screen left, each decoding its own clip.
	struct wl_output *chosen = NULL;
	if (want && !outputs_unnamed && !(chosen = find_output(want))) {
		fprintf(stderr, "livewall: output %s not connected; waiting for it\n", want);
		while (!(chosen = find_output(want)))
			if (wl_display_dispatch(dpy) < 0) return 1;
	}

	surface = wl_compositor_create_surface(comp);
	// chosen output (per-output wallpaper) or NULL (compositor's primary).
	layer_surface = zwlr_layer_shell_v1_get_layer_surface(
		layer_shell, surface, chosen, ZWLR_LAYER_SHELL_V1_LAYER_BACKGROUND, "ryogami-live");
	zwlr_layer_surface_v1_add_listener(layer_surface, &ls_listener, NULL);
	zwlr_layer_surface_v1_set_anchor(layer_surface,
		ZWLR_LAYER_SURFACE_V1_ANCHOR_TOP | ZWLR_LAYER_SURFACE_V1_ANCHOR_BOTTOM |
		ZWLR_LAYER_SURFACE_V1_ANCHOR_LEFT | ZWLR_LAYER_SURFACE_V1_ANCHOR_RIGHT);
	zwlr_layer_surface_v1_set_exclusive_zone(layer_surface, -1);
	zwlr_layer_surface_v1_set_size(layer_surface, 0, 0);
	wl_surface_commit(surface);
	// wait for the configure that carries the output size
	while (running && !configured && wl_display_dispatch(dpy) >= 0) {}
	if (!configured) return 1; // the output went away first
	if (screen_w <= 0 || screen_h <= 0) { screen_w = 1920; screen_h = 1080; }

	// ---- libav: open + find video stream + SW decoder ----
	AVFormatContext *fmt = NULL;
	if (avformat_open_input(&fmt, path, NULL, NULL) < 0) { fprintf(stderr, "open %s failed\n", path); return 1; }
	avformat_find_stream_info(fmt, NULL);
	const AVCodec *codec = NULL;
	int vid = av_find_best_stream(fmt, AVMEDIA_TYPE_VIDEO, -1, -1, &codec, 0);
	if (vid < 0) { fprintf(stderr, "no video stream\n"); return 1; }
	// Hardware decode makes a 4K clip cost a few percent of a core instead of
	// ~15% (AV1: most of two). Only the decode driver maps in, never EGL/GL.
	const AVCodecParameters *par = fmt->streams[vid]->codecpar;
	const AVCodec *best = hw_decoder(codec);
	size_t used;
	AVCodecContext *dec = open_decoder(best, par, 0, &used);
	// A decoder that needs the GPU tries each in turn: on two GPUs the first to
	// open may be the one that cannot take the clip.
	while (best != codec && dec && hw_pix != AV_PIX_FMT_NONE && !decodes_on_hw(fmt, vid, dec)) {
		avcodec_free_context(&dec);
		dec = open_decoder(best, par, used + 1, &used);
	}
	if (best != codec && (!dec || hw_pix == AV_PIX_FMT_NONE)) {
		fprintf(stderr, "livewall: no hw decode for this clip; using %s\n", codec->name);
		avcodec_free_context(&dec);
		dec = open_decoder(codec, par, HW_TRIES, &used);
	}
	if (!dec) { fprintf(stderr, "codec open failed\n"); return 1; }

	int src_w = dec->width, src_h = dec->height;
	if (src_w < 2) src_w = 2;
	if (src_h < 2) src_h = 2;

	// Aspect-correct mapping. The buffer is decoded small (width capped at
	// cap_w) and wp_viewport upscales it to the screen on the compositor GPU
	// for free. fill keeps a video-aspect buffer and crops it to the screen
	// via the viewport source rect (cover); fit decodes into a screen-aspect
	// buffer with the frame centred, leaving the shm zero-fill as black bars
	// (so fit stays on shm: a GPU surface has no such guarantee).
	int sws_w, sws_h, dst_ox = 0, dst_oy = 0;
	int crop_x = 0, crop_y = 0, crop_w = 0, crop_h = 0;
	if (fit) {
		render_w = src_w <= cap_w ? src_w : cap_w;
		render_h = (int)((long)render_w * screen_h / screen_w);
		render_w &= ~1; render_h &= ~1;
		if (render_w < 2) render_w = 2;
		if (render_h < 2) render_h = 2;
		if ((long)src_w * render_h > (long)render_w * src_h) { // src wider than buffer
			sws_w = render_w;
			sws_h = (int)((long)render_w * src_h / src_w);
		} else {
			sws_h = render_h;
			sws_w = (int)((long)render_h * src_w / src_h);
		}
		sws_w &= ~1; sws_h &= ~1;
		if (sws_w < 2) sws_w = 2;
		if (sws_h < 2) sws_h = 2;
		if (sws_w > render_w) sws_w = render_w;
		if (sws_h > render_h) sws_h = render_h;
		dst_ox = ((render_w - sws_w) / 2) & ~1;
		dst_oy = ((render_h - sws_h) / 2) & ~1;
	} else {
		render_w = src_w <= cap_w ? src_w : cap_w;
		render_h = (int)((long)src_h * render_w / src_w);
		render_w &= ~1; render_h &= ~1;
		if (render_w < 2) render_w = 2;
		if (render_h < 2) render_h = 2;
		sws_w = render_w; sws_h = render_h;
		crop_w = render_w; crop_h = render_h;
		if ((long)render_w * screen_h > (long)render_h * screen_w) { // buffer wider than screen
			crop_w = (int)((long)render_h * screen_w / screen_h);
			crop_x = (render_w - crop_w) / 2;
		} else {
			crop_h = (int)((long)render_w * screen_h / screen_w);
			crop_y = (render_h - crop_h) / 2;
		}
		if (crop_w < 1) crop_w = 1;
		if (crop_h < 1) crop_h = 1;
	}

	viewport = wp_viewporter_get_viewport(viewporter, surface);
	if (!fit)
		wp_viewport_set_source(viewport,
			wl_fixed_from_int(crop_x), wl_fixed_from_int(crop_y),
			wl_fixed_from_int(crop_w), wl_fixed_from_int(crop_h));
	wp_viewport_set_destination(viewport, screen_w, screen_h);

	AVRational afr = fmt->streams[vid]->avg_frame_rate;
	double fps = (afr.num > 0 && afr.den > 0) ? av_q2d(afr) : 30.0;
	if (fps < 1 || fps > 240) fps = 30.0;
	int64_t frame_ns = (int64_t)(1e9 / fps);

	// sws is built lazily from the first decoded frame's real pixel format:
	// with hw decode dec->pix_fmt is a GPU surface format and the frame we
	// actually scale is the software copy transferred off the GPU (NV12 etc).
	struct SwsContext *sws = NULL;
	enum AVPixelFormat sws_src_fmt = AV_PIX_FMT_NONE;
	AVFrame *sw_frame = av_frame_alloc();

	AVPacket *pkt = av_packet_alloc();
	AVFrame *frame = av_frame_alloc();
	fprintf(stderr, "livewall: %dx%d src -> %dx%d buffer (%s) -> %dx%d screen @ %.1ffps\n",
	        src_w, src_h, render_w, render_h, fit ? "fit" : "fill", screen_w, screen_h, fps);

	int64_t next = now_ns();
	int announced = 0, have_buffers = 0, on_gpu = 0;
	int missed = 0; // decoded frames in a row that could not be shown
	while (running) {
		// Wait until the compositor is ready for a new frame. While the surface
		// is occluded no callback arrives, so this idles (no decode, no CPU)
		// until the wallpaper is visible again, then draws a fresh frame.
		while (running && frame_pending) {
			if (wl_display_dispatch(dpy) < 0) { running = 0; break; }
		}
		if (!running) break;

		// pull one decoded frame (loop the file at EOF)
		int got = 0, ends = 0;
		while (!got && running) {
			int rp = av_read_frame(fmt, pkt);
			if (rp < 0) { // EOF: seek back to start, flush, keep looping
				// A second end without a frame: the decoder is lost (a GPU reset, say).
				// Exit, and the daemon starts a new player, or in the end keeps the still.
				if (++ends > 1) { fprintf(stderr, "livewall: nothing decodes any more\n"); return 1; }
				av_seek_frame(fmt, vid, 0, AVSEEK_FLAG_BACKWARD);
				avcodec_flush_buffers(dec);
				continue;
			}
			if (pkt->stream_index != vid) { av_packet_unref(pkt); continue; }
			int rs = avcodec_send_packet(dec, pkt);
			av_packet_unref(pkt);
			if (rs < 0) continue;
			int rr = avcodec_receive_frame(dec, frame);
			if (rr == 0) got = 1;
		}
		if (!running) break;

		// Only a decoded frame tells whether the decoder really runs on VA-API.
		if (!have_buffers) {
			on_gpu = !fit && frame->format == AV_PIX_FMT_VAAPI && gpu_init(frame) == 0;
			if (!on_gpu && alloc_buffers() < 0) return 1;
			have_buffers = 1;
			fprintf(stderr, "livewall: frames via %s\n", on_gpu ? "dmabuf" : "shm");
		}

		struct buffer *pool = on_gpu ? gpu_bufs : bufs;
		struct buffer *b = free_buffer(pool);
		if (!b) { // all buffers in flight; give the compositor a moment
			pump_until(now_ns() + frame_ns);
			b = free_buffer(pool);
			// After a second they are not coming back: dmabufs give way to shm below,
			// shm to a new player. Time spent hidden is not counted, it never gets here.
			if (!b && ++missed < fps) { av_frame_unref(frame); continue; }
			if (!b && !on_gpu) { fprintf(stderr, "livewall: no shm buffer came back\n"); return 1; }
		}

		if (on_gpu && (!b || frame->format != AV_PIX_FMT_VAAPI || gpu_convert(frame, b->surface) < 0)) {
			fprintf(stderr, "livewall: %s; frames via shm\n", b ? "GPU conversion failed" : "no dmabuf came back");
			on_gpu = missed = 0;
			if (alloc_buffers() < 0) return 1;
			b = free_buffer(bufs);
		}
		if (!on_gpu) {
			gpu_free();
			// With hw decode the frame lives on the GPU; copy it back to system
			// memory so swscale can read it. Software frames pass straight through.
			AVFrame *src = frame;
			if (hw_pix != AV_PIX_FMT_NONE && frame->format == hw_pix) {
				if (av_hwframe_transfer_data(sw_frame, frame, 0) < 0) {
					av_frame_unref(frame);
					if (++missed >= fps) { fprintf(stderr, "livewall: no frame can be read back\n"); return 1; }
					pump_until(now_ns() + frame_ns); // retry at frame pace, not flat out
					continue;
				}
				src = sw_frame;
			}
			if (!sws || sws_src_fmt != (enum AVPixelFormat)src->format) {
				if (sws) sws_freeContext(sws);
				sws = sws_getContext(src_w, src_h, (enum AVPixelFormat)src->format,
					sws_w, sws_h, AV_PIX_FMT_BGRA, SWS_BILINEAR, NULL, NULL, NULL);
				sws_src_fmt = (enum AVPixelFormat)src->format;
				if (!sws) { fprintf(stderr, "sws init failed\n"); av_frame_unref(frame); break; }
			}
			uint8_t *dst[4] = { b->data + (size_t)dst_oy * stride + (size_t)dst_ox * 4, NULL, NULL, NULL };
			int dstride[4] = { stride, 0, 0, 0 };
			sws_scale(sws, (const uint8_t *const *)src->data, src->linesize, 0, src_h, dst, dstride);
			if (src == sw_frame) av_frame_unref(sw_frame);
		}
		av_frame_unref(frame);

		b->busy = 1;
		missed = 0;
		struct wl_callback *cb = wl_surface_frame(surface);
		wl_callback_add_listener(cb, &frame_listener, NULL);
		frame_pending = 1;
		wl_surface_attach(surface, b->wl_buf, 0, 0);
		wl_surface_damage_buffer(surface, 0, 0, render_w, render_h);
		wl_surface_commit(surface);
		if (!announced) {
			// First real frame is on its way: tell ryoku-shell the wallpaper is
			// live so the backdrop steps aside. Flush so the frame lands first.
			announced = 1;
			wl_display_flush(dpy);
			printf("READY\n");
			fflush(stdout);
		}

		next += frame_ns;
		int64_t t = now_ns();
		if (next < t) next = t; // don't accumulate lag
		pump_until(next);
	}
	if (sws) sws_freeContext(sws);
	av_frame_free(&sw_frame);

	return 0;
}
