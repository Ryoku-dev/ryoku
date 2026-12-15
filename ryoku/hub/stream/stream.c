#include <arpa/inet.h>
#include <drm_fourcc.h>
#include <errno.h>
#include <linux/dma-buf.h>
#include <stdint.h>
#include <sys/ioctl.h>
#include <sys/mman.h>
#include <sys/stat.h>
#include <sys/socket.h>
#include <stdio.h>
#include <stdlib.h>
#include <unistd.h>
#include <pipewire/pipewire.h>
#include <spa/param/video/format-utils.h>
#include <libavcodec/avcodec.h>
#include <libavutil/imgutils.h>
#include <libswscale/swscale.h>

struct capture {
    struct pw_main_loop *main;
    struct pw_stream *stream;
    struct spa_source *timer;
    enum AVPixelFormat source;
    uint8_t *scratch;
    int width, height, limit, fps;
    struct SwsContext *scale;
    AVCodecContext *encoder;
    AVFrame *frame;
    AVPacket *packet;
    int64_t pts, next;
};

static void reset(struct capture *c) {
    avcodec_free_context(&c->encoder);
    sws_freeContext(c->scale);
    c->scale = NULL;
    av_freep(&c->scratch);
    av_frame_unref(c->frame);
    c->pts = c->next = 0;
}

static void format(void *data, uint32_t id, const struct spa_pod *param) {
    struct capture *c = data;
    if (id != SPA_PARAM_Format) return;
    reset(c);
    if (!param) return;
    struct spa_video_info_raw raw = {0};
    if (spa_format_video_raw_parse(param, &raw) < 0 ||
        raw.size.width < 2 || raw.size.height < 2 ||
        raw.size.width > 16384 || raw.size.height > 16384) goto fail;
    if (raw.flags & SPA_VIDEO_FLAG_MODIFIER_FIXATION_REQUIRED) return;
    if (raw.flags & SPA_VIDEO_FLAG_MODIFIER) {
        if (raw.modifier != DRM_FORMAT_MOD_LINEAR) goto fail;
        c->scratch = av_malloc((size_t)FFALIGN(raw.size.width * 4, 64) * raw.size.height);
        if (!c->scratch) goto fail;
    }
    switch (raw.format) {
    case SPA_VIDEO_FORMAT_BGRx:
    case SPA_VIDEO_FORMAT_BGRA: c->source = AV_PIX_FMT_BGRA; break;
    case SPA_VIDEO_FORMAT_RGBx:
    case SPA_VIDEO_FORMAT_RGBA: c->source = AV_PIX_FMT_RGBA; break;
    case SPA_VIDEO_FORMAT_RGB: c->source = AV_PIX_FMT_RGB24; break;
    case SPA_VIDEO_FORMAT_BGR: c->source = AV_PIX_FMT_BGR24; break;
    default: goto fail;
    }
    c->width = raw.size.width;
    c->height = raw.size.height;
    int longest = FFMAX(c->width, c->height);
    int shortest = FFMIN(c->width, c->height);
    int edge = FFMIN(FFMIN(longest, c->limit), (c->limit * 9 / 16) * longest / shortest);
    int w = (c->width * edge / longest) & ~1;
    int h = (c->height * edge / longest) & ~1;
    if (w < 2 || h < 2) goto fail;
    c->scale = sws_getContext(c->width, c->height, c->source, w, h, AV_PIX_FMT_YUV420P,
                              SWS_FAST_BILINEAR, NULL, NULL, NULL);
    const AVCodec *codec = avcodec_find_encoder_by_name("libx264");
    if (!codec) codec = avcodec_find_encoder_by_name("libopenh264");
    if (!c->scale || !codec) goto fail;
    AVCodecContext *enc = c->encoder = avcodec_alloc_context3(codec);
    if (!enc) goto fail;
    enc->width = w;
    enc->height = h;
    enc->pix_fmt = AV_PIX_FMT_YUV420P;
    enc->time_base = (AVRational){1, c->fps};
    enc->framerate = (AVRational){c->fps, 1};
    enc->max_b_frames = 0;
    enc->gop_size = c->fps;
    enc->bit_rate = enc->rc_max_rate = c->limit == 1280 ? 4000000 : 10000000;
    enc->rc_buffer_size = enc->bit_rate / 4;
    enc->flags |= AV_CODEC_FLAG_LOW_DELAY;
    AVDictionary *options = NULL;
    if (!strcmp(codec->name, "libx264")) {
        av_dict_set(&options, "preset", "ultrafast", 0);
        av_dict_set(&options, "tune", "zerolatency", 0);
        av_dict_set(&options, "profile", "baseline", 0);
        av_dict_set(&options, "x264-params", "repeat-headers=1:annexb=1:scenecut=0", 0);
    }
    int status = avcodec_open2(enc, codec, &options);
    av_dict_free(&options);
    if (status < 0) goto fail;
    c->frame->format = enc->pix_fmt;
    c->frame->width = w;
    c->frame->height = h;
    if (av_frame_get_buffer(c->frame, 32) < 0) goto fail;
    uint8_t buf[256];
    struct spa_pod_builder b = SPA_POD_BUILDER_INIT(buf, sizeof(buf));
    int types = c->scratch ? 1 << SPA_DATA_DmaBuf : (1 << SPA_DATA_MemFd) | (1 << SPA_DATA_MemPtr);
    const struct spa_pod *memory = spa_pod_builder_add_object(&b,
        SPA_TYPE_OBJECT_ParamBuffers, SPA_PARAM_Buffers,
        SPA_PARAM_BUFFERS_dataType, SPA_POD_CHOICE_FLAGS_Int(types));
    if (pw_stream_update_params(c->stream, &memory, 1) < 0) goto fail;
    return;
fail:
    reset(c);
    pw_main_loop_quit(c->main);
}

static bool encode(struct capture *c) {
    c->frame->pts = c->pts++;
    if (avcodec_send_frame(c->encoder, c->frame) < 0) return false;
    AVPacket *p = c->packet;
    for (;;) {
        int status = avcodec_receive_packet(c->encoder, p);
        if (status == AVERROR(EAGAIN)) return true;
        if (status < 0 || p->size <= 0 || p->size > (4 << 20)) return false;
        uint16_t size[] = {htons(c->frame->width), htons(c->frame->height)};
        uint32_t bytes = htonl(p->size);
        if (!fwrite(size, sizeof(size), 1, stdout) || !fwrite(&bytes, sizeof(bytes), 1, stdout) ||
            !fwrite(p->data, p->size, 1, stdout) || fflush(stdout)) return false;
        av_packet_unref(p);
    }
}

static void arm(struct capture *c, int64_t delay) {
    struct timespec t = {.tv_nsec = delay};
    pw_loop_update_timer(pw_main_loop_get_loop(c->main), c->timer, &t, NULL, false);
}

struct mapping {
    uint8_t *base;
    size_t size;
};

static void unmap(void *data, struct pw_buffer *buffer) {
    struct mapping *m = buffer->user_data;
    if (!m) return;
    munmap(m->base, m->size);
    free(m);
    buffer->user_data = NULL;
}

static bool sync_read(int fd, uint64_t phase) {
    struct dma_buf_sync sync = { .flags = DMA_BUF_SYNC_READ | phase };
    int result;
    do {
        result = ioctl(fd, DMA_BUF_IOCTL_SYNC, &sync);
    } while (result < 0 && (errno == EAGAIN || errno == EINTR));
    return result == 0;
}

static bool convert(struct capture *c, struct pw_buffer *buffer) {
    struct spa_buffer *buf = buffer->buffer;
    if (buf->n_datas != 1) return false;
    struct spa_data *d = &buf->datas[0];
    struct spa_chunk *ch = d->chunk;
    int row = c->width * (c->source == AV_PIX_FMT_RGB24 || c->source == AV_PIX_FMT_BGR24 ? 3 : 4);
    if (!ch || !ch->size || ch->stride < row ||
        (ch->flags & (SPA_CHUNK_FLAG_CORRUPTED | SPA_CHUNK_FLAG_EMPTY))) return false;
    uint64_t bytes = (uint64_t)ch->stride * (c->height - 1) + row;
    const uint8_t *src[4] = {0};
    int stride[] = {ch->stride, 0, 0, 0};
    if (av_frame_make_writable(c->frame) < 0) return false;
    if (c->scratch) {
        if (d->type != SPA_DATA_DmaBuf || d->fd < 0 || d->fd > INT_MAX) return false;
        struct mapping *m = buffer->user_data;
        if (!m) {
            // DMA-BUF producers may report a sentinel size. Bound the mapping by the actual allocation.
            struct stat st;
            if (fstat(d->fd, &st) || st.st_size <= 0 || st.st_size > 1LL << 30) return false;
            m = malloc(sizeof(*m));
            if (!m) return false;
            m->size = st.st_size;
            m->base = mmap(NULL, m->size, PROT_READ, MAP_SHARED, d->fd, 0);
            if (m->base == MAP_FAILED) {
                free(m);
                return false;
            }
            buffer->user_data = m;
        }
        uint64_t offset = (uint64_t)d->mapoffset + ch->offset;
        if (offset + bytes > m->size || !sync_read(d->fd, DMA_BUF_SYNC_START)) return false;
        // GPU-backed linear memory can be uncached. Copy once with streaming loads.
        stride[0] = FFALIGN(row, 64);
        if (!(offset % 64) && !(ch->stride % 64) &&
            offset + (uint64_t)ch->stride * c->height <= m->size)
            av_image_copy_plane_uc_from(c->scratch, stride[0], m->base + offset, ch->stride, row, c->height);
        else
            av_image_copy_plane(c->scratch, stride[0], m->base + offset, ch->stride, row, c->height);
        if (!sync_read(d->fd, DMA_BUF_SYNC_END)) return false;
        src[0] = c->scratch;
    } else {
        if (!d->data || (d->type != SPA_DATA_MemFd && d->type != SPA_DATA_MemPtr) ||
            bytes > ch->size || ch->offset + bytes > d->maxsize) return false;
        src[0] = (const uint8_t *)d->data + ch->offset;
    }
    int rows = sws_scale(c->scale, src, stride, 0, c->height, c->frame->data, c->frame->linesize);
    return rows == c->frame->height;
}

static void process(void *data) {
    struct capture *c = data;
    if (!c->encoder) return;
    struct timespec t;
    clock_gettime(CLOCK_MONOTONIC, &t);
    int64_t now = t.tv_sec * 1000000000LL + t.tv_nsec;
    if (now < c->next) {
        arm(c, c->next - now);
        return;
    }
    struct pw_buffer *latest = NULL, *p;
    while ((p = pw_stream_dequeue_buffer(c->stream))) {
        if (latest) pw_stream_queue_buffer(c->stream, latest);
        latest = p;
    }
    if (!latest) return;
    bool valid = convert(c, latest);
    pw_stream_queue_buffer(c->stream, latest);
    if (!valid) return;
    c->next = now + 1000000000 / c->fps;
    if (!encode(c)) pw_main_loop_quit(c->main);
    if (c->pts == 1) arm(c, 100000000);
}

static void tick(void *data, uint64_t count) {
    struct capture *c = data;
    process(c);
    // Prime Android decoders that wait for a second frame on an idle desktop.
    if (c->pts == 1 && !encode(c)) pw_main_loop_quit(c->main);
}

static void state(void *data, enum pw_stream_state old, enum pw_stream_state value, const char *error) {
    struct capture *c = data;
    if (value == PW_STREAM_STATE_ERROR || value == PW_STREAM_STATE_UNCONNECTED)
        pw_main_loop_quit(c->main);
}

static const struct spa_pod *video_format(struct spa_pod_builder *b, struct capture *c, bool dma) {
    struct spa_pod_frame frame, choice;
    spa_pod_builder_push_object(b, &frame, SPA_TYPE_OBJECT_Format, SPA_PARAM_EnumFormat);
    spa_pod_builder_add(b,
        SPA_FORMAT_mediaType, SPA_POD_Id(SPA_MEDIA_TYPE_video),
        SPA_FORMAT_mediaSubtype, SPA_POD_Id(SPA_MEDIA_SUBTYPE_raw),
        SPA_FORMAT_VIDEO_size, SPA_POD_CHOICE_RANGE_Rectangle(
            &SPA_RECTANGLE(c->limit, c->limit * 9 / 16), &SPA_RECTANGLE(2, 2), &SPA_RECTANGLE(16384, 16384)),
        SPA_FORMAT_VIDEO_framerate, SPA_POD_CHOICE_RANGE_Fraction(
            &SPA_FRACTION(c->fps, 1), &SPA_FRACTION(0, 1), &SPA_FRACTION(480, 1)), 0);
    if (dma) {
        spa_pod_builder_add(b, SPA_FORMAT_VIDEO_format, SPA_POD_CHOICE_ENUM_Id(5, SPA_VIDEO_FORMAT_BGRx,
            SPA_VIDEO_FORMAT_BGRx, SPA_VIDEO_FORMAT_BGRA, SPA_VIDEO_FORMAT_RGBx, SPA_VIDEO_FORMAT_RGBA), 0);
        spa_pod_builder_prop(b, SPA_FORMAT_VIDEO_modifier,
            SPA_POD_PROP_FLAG_MANDATORY | SPA_POD_PROP_FLAG_DONT_FIXATE);
        spa_pod_builder_push_choice(b, &choice, SPA_CHOICE_Enum, 0);
        // The default and the supported alternative must both be listed.
        spa_pod_builder_long(b, DRM_FORMAT_MOD_LINEAR);
        spa_pod_builder_long(b, DRM_FORMAT_MOD_LINEAR);
        spa_pod_builder_pop(b, &choice);
    } else {
        spa_pod_builder_add(b, SPA_FORMAT_VIDEO_format, SPA_POD_CHOICE_ENUM_Id(7, SPA_VIDEO_FORMAT_BGRx,
            SPA_VIDEO_FORMAT_BGRx, SPA_VIDEO_FORMAT_BGRA, SPA_VIDEO_FORMAT_RGBx,
            SPA_VIDEO_FORMAT_RGBA, SPA_VIDEO_FORMAT_RGB, SPA_VIDEO_FORMAT_BGR), 0);
    }
    return spa_pod_builder_pop(b, &frame);
}

int main(int argc, char **argv) {
    char *end;
    if (argc != 4 || !*argv[1]) return 2;
    unsigned long node = strtoul(argv[1], &end, 10);
    if (*end || node >= PW_ID_ANY ||
        (strcmp(argv[2], "1280") && strcmp(argv[2], "1920")) ||
        (strcmp(argv[3], "30") && strcmp(argv[3], "60"))) return 2;
    struct sockaddr_storage peer;
    socklen_t len = sizeof(peer);
    if (getpeername(3, (struct sockaddr *)&peer, &len) || peer.ss_family != AF_UNIX) return 2;
    pw_init(NULL, NULL);
    av_log_set_level(AV_LOG_ERROR);
    struct capture c = {.limit = atoi(argv[2]), .fps = atoi(argv[3])};
    c.main = pw_main_loop_new(NULL);
    if (!c.main) return 1;
    struct pw_loop *loop = pw_main_loop_get_loop(c.main);
    struct pw_context *context = pw_context_new(loop, NULL, 0);
    if (!context) return 1;
    struct pw_core *core = pw_context_connect_fd(context, 3, NULL, 0);
    if (!core) return 1;
    c.frame = av_frame_alloc();
    c.packet = av_packet_alloc();
    c.timer = pw_loop_add_timer(loop, tick, &c);
    c.stream = pw_stream_new(core, "Ryoku Hub", pw_properties_new(
        PW_KEY_MEDIA_TYPE, "Video", PW_KEY_MEDIA_CATEGORY, "Capture", PW_KEY_MEDIA_ROLE, "Screen",
        "node.dont-fallback", "true", NULL));
    if (!c.frame || !c.packet || !c.timer || !c.stream) return 1;
    static const struct pw_stream_events events = {
        PW_VERSION_STREAM_EVENTS, .state_changed = state, .param_changed = format,
        .remove_buffer = unmap, .process = process
    };
    struct spa_hook listener;
    pw_stream_add_listener(c.stream, &listener, &events, &c);
    uint8_t buf[1024];
    struct spa_pod_builder b = SPA_POD_BUILDER_INIT(buf, sizeof(buf));
    const struct spa_pod *video[] = {video_format(&b, &c, false), video_format(&b, &c, true)};
    if (pw_stream_connect(c.stream, PW_DIRECTION_INPUT, node, PW_STREAM_FLAG_AUTOCONNECT |
                          PW_STREAM_FLAG_MAP_BUFFERS | PW_STREAM_FLAG_DONT_RECONNECT, video, 2) < 0) return 1;
    pw_main_loop_run(c.main);
    pw_stream_destroy(c.stream);
    pw_loop_destroy_source(loop, c.timer);
    pw_core_disconnect(core);
    pw_context_destroy(context);
    pw_main_loop_destroy(c.main);
    reset(&c);
    av_frame_free(&c.frame);
    av_packet_free(&c.packet);
    pw_deinit();
    return 1;
}
