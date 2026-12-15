#include <assert.h>
#include <drm_fourcc.h>
#include <fcntl.h>
#include <gbm.h>
#include <linux/dma-buf.h>
#include <pipewire/pipewire.h>
#include <spa/param/video/format-utils.h>
#include <stdio.h>
#include <sys/ioctl.h>
#include <sys/mman.h>
#include <unistd.h>

static struct gbm_device *dev;
static struct pw_stream *stream;
static struct gbm_bo *bo;
static int dmabuf;
static uint32_t stride;
static void make_buffer(const char *node) {
    int device = open(node, O_RDWR | O_CLOEXEC);
    assert(device >= 0);
    dev = gbm_create_device(device);
    uint64_t linear = 0;
    bo = gbm_bo_create_with_modifiers2(dev, 1280, 722, GBM_FORMAT_XRGB8888, &linear, 1,
                                       GBM_BO_USE_RENDERING);
    assert(bo);
    dmabuf = gbm_bo_get_fd(bo);
    stride = gbm_bo_get_stride(bo);
    size_t size = stride * 722;
    // Green prefix followed by the red/blue test image.
    uint32_t *ptr = mmap(NULL, size, PROT_READ | PROT_WRITE, MAP_SHARED, dmabuf, 0);
    assert(ptr != MAP_FAILED);
    struct dma_buf_sync sync = {.flags = DMA_BUF_SYNC_WRITE | DMA_BUF_SYNC_START};
    assert(!ioctl(dmabuf, DMA_BUF_IOCTL_SYNC, &sync));
    for (int y = 0; y < 722; y++)
        for (int x = 0; x < 1280; x++)
            ptr[y * stride / 4 + x] = y < 2 ? 0x00ff00 : x < 640 ? 0xff0000 : 0x0000ff;
    sync.flags = DMA_BUF_SYNC_WRITE | DMA_BUF_SYNC_END;
    assert(!ioctl(dmabuf, DMA_BUF_IOCTL_SYNC, &sync));
    munmap(ptr, size);
}

static const struct spa_pod *caps(struct spa_pod_builder *b, bool many) {
    struct spa_pod_frame f, c;
    spa_pod_builder_push_object(b, &f, SPA_TYPE_OBJECT_Format, SPA_PARAM_EnumFormat);
    spa_pod_builder_add(
        b, SPA_FORMAT_mediaType, SPA_POD_Id(SPA_MEDIA_TYPE_video), SPA_FORMAT_mediaSubtype,
        SPA_POD_Id(SPA_MEDIA_SUBTYPE_raw), SPA_FORMAT_VIDEO_format, SPA_POD_Id(SPA_VIDEO_FORMAT_BGRx),
        SPA_FORMAT_VIDEO_size, SPA_POD_Rectangle(&SPA_RECTANGLE(1280, 720)), SPA_FORMAT_VIDEO_framerate,
        SPA_POD_Fraction(&SPA_FRACTION(0, 1)), SPA_FORMAT_VIDEO_maxFramerate,
        SPA_POD_CHOICE_RANGE_Fraction(&SPA_FRACTION(60, 1), &SPA_FRACTION(1, 1), &SPA_FRACTION(60, 1)), 0);
    spa_pod_builder_prop(b, SPA_FORMAT_VIDEO_modifier,
                         SPA_POD_PROP_FLAG_MANDATORY | (many ? SPA_POD_PROP_FLAG_DONT_FIXATE : 0));
    spa_pod_builder_push_choice(b, &c, SPA_CHOICE_Enum, 0);
    spa_pod_builder_long(b, many ? 0x12345678 : 0);
    if (many) spa_pod_builder_long(b, 0x12345678);
    spa_pod_builder_long(b, 0);
    spa_pod_builder_pop(b, &c);
    return spa_pod_builder_pop(b, &f);
}

static void format(void *unused, uint32_t id, const struct spa_pod *p) {
    if (!p || id != SPA_PARAM_Format) return;
    uint8_t buf[2048];
    struct spa_pod_builder b = SPA_POD_BUILDER_INIT(buf, sizeof(buf));
    struct spa_video_info_raw raw = {0};
    assert(spa_format_video_raw_parse(p, &raw) >= 0);

    assert(raw.flags & SPA_VIDEO_FLAG_MODIFIER);
    assert(raw.modifier == 0);
    if (raw.flags & SPA_VIDEO_FLAG_MODIFIER_FIXATION_REQUIRED) {
        const struct spa_pod *v[] = {caps(&b, false), caps(&b, true)};
        pw_stream_update_params(stream, v, 2);
        return;
    }
    const struct spa_pod *memory = spa_pod_builder_add_object(
        &b, SPA_TYPE_OBJECT_ParamBuffers, SPA_PARAM_Buffers, SPA_PARAM_BUFFERS_buffers,
        SPA_POD_CHOICE_RANGE_Int(4, 2, 16), SPA_PARAM_BUFFERS_blocks, SPA_POD_Int(1),
        SPA_PARAM_BUFFERS_dataType, SPA_POD_CHOICE_FLAGS_Int(1 << SPA_DATA_DmaBuf));
    assert(pw_stream_update_params(stream, &memory, 1) >= 0);
}

static void added(void *unused, struct pw_buffer *buffer) {
    struct spa_data *d = buffer->buffer->datas;
    assert(d->type & (1 << SPA_DATA_DmaBuf));
    d->type = SPA_DATA_DmaBuf;
    // Some portal producers set both size fields to 1, with the real pixels at a nonzero offset.
    d->maxsize = 1;
    d->fd = dmabuf;
    d->flags = SPA_DATA_FLAG_READWRITE;
    d->chunk->stride = stride;
    d->chunk->offset = 2 * stride;
}
static void state(void *u, enum pw_stream_state old, enum pw_stream_state v, const char *err) {
    if (v == PW_STREAM_STATE_PAUSED && old == PW_STREAM_STATE_CONNECTING) {
        printf("%u\n", pw_stream_get_node_id(stream));
        fflush(stdout);
    }
}
static void process(void *u) {
    struct pw_buffer *p = pw_stream_dequeue_buffer(stream);
    if (!p) return;
    p->buffer->datas->chunk->size = 1;
    p->buffer->datas->chunk->flags = 0;
    pw_stream_queue_buffer(stream, p);
}
static void tick(void *u, uint64_t count) {
    if (pw_stream_get_state(stream, NULL) == PW_STREAM_STATE_STREAMING) pw_stream_trigger_process(stream);
}
int main(int argc, char **argv) {
    if (argc != 3) return 2;
    make_buffer(argv[1]);
    pw_init(NULL, NULL);
    struct pw_main_loop *main = pw_main_loop_new(NULL);
    struct pw_loop *loop = pw_main_loop_get_loop(main);
    struct pw_properties *props =
        pw_properties_new(PW_KEY_MEDIA_TYPE, "Video", PW_KEY_MEDIA_CATEGORY, "Capture", PW_KEY_MEDIA_ROLE,
                          "Screen", PW_KEY_MEDIA_CLASS, "Video/Source", PW_KEY_NODE_NAME, "testdma", NULL);
    struct pw_stream_events ev = {PW_VERSION_STREAM_EVENTS, .state_changed = state, .param_changed = format,
                                  .add_buffer = added, .process = process};
    stream = pw_stream_new_simple(loop, "testdma", props, &ev, NULL);
    struct spa_source *timer = pw_loop_add_timer(loop, tick, NULL);
    struct timespec t = {.tv_nsec = 16666666};
    pw_loop_update_timer(loop, timer, &t, &t, false);
    uint8_t buf[1024];
    struct spa_pod_builder b = SPA_POD_BUILDER_INIT(buf, sizeof(buf));
    const struct spa_pod *pod = caps(&b, !strcmp(argv[2], "many"));
    assert(pw_stream_connect(stream, PW_DIRECTION_OUTPUT, PW_ID_ANY,
                             PW_STREAM_FLAG_DRIVER | PW_STREAM_FLAG_ALLOC_BUFFERS, &pod, 1) >= 0);
    return pw_main_loop_run(main);
}
