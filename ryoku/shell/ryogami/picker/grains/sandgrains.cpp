#include "sandgrains.h"

#include <QSGGeometryNode>
#include <QSGMaterial>
#include <QSGMaterialShader>
#include <QSGTextureProvider>
#include <QSGTexture>

#include <cstring>

namespace {

class GrainMaterial : public QSGMaterial
{
public:
    GrainMaterial() { setFlag(Blending); setFlag(RequiresFullMatrix); }

    QSGMaterialType *type() const override
    {
        static QSGMaterialType type;
        return &type;
    }

    QSGMaterialShader *createShader(QSGRendererInterface::RenderMode) const override;

    QPointer<QSGTextureProvider> frames[2];
    float progress;
    float size[2];
    float grid[2];
    int style;
    int incoming;
    int sharpen;
};

class GrainShader final : public QSGMaterialShader
{
public:
    GrainShader()
    {
        setShaderFileName(VertexStage, QStringLiteral(":/ryogami/grains/sandgrain.vert.qsb"));
        setShaderFileName(FragmentStage, QStringLiteral(":/ryogami/grains/sandgrain.frag.qsb"));
    }

    bool updateUniformData(RenderState &state, QSGMaterial *material, QSGMaterial *) override
    {
        auto *m = static_cast<GrainMaterial *>(material);
        auto *buf = state.uniformData();
        Q_ASSERT(buf->size() >= 100);
        const float opacity = state.opacity();
        std::memcpy(buf->data(), state.combinedMatrix().constData(), 64);
        std::memcpy(buf->data() + 64, &opacity, 4);
        std::memcpy(buf->data() + 68, &m->progress, 4);
        std::memcpy(buf->data() + 72, m->size, 8);
        std::memcpy(buf->data() + 80, m->grid, 8);
        std::memcpy(buf->data() + 88, &m->style, 4);
        std::memcpy(buf->data() + 92, &m->incoming, 4);
        std::memcpy(buf->data() + 96, &m->sharpen, 4);
        return true;
    }

    void updateSampledImage(RenderState &state, int binding, QSGTexture **texture,
                            QSGMaterial *material, QSGMaterial *) override
    {
        auto *m = static_cast<GrainMaterial *>(material);
        const auto &provider = m->frames[binding - 1];
        *texture = provider ? provider->texture() : nullptr;
        if (*texture)
            (*texture)->commitTextureOperations(state.rhi(), state.resourceUpdateBatch());
    }
};

QSGMaterialShader *GrainMaterial::createShader(QSGRendererInterface::RenderMode) const
{
    return new GrainShader;
}

class GrainNode final : public QSGGeometryNode
{
public:
    GrainNode() : mesh(QSGGeometry::defaultAttributes_TexturedPoint2D(), 0, 0, QSGGeometry::UnsignedIntType)
    {
        mesh.setDrawingMode(QSGGeometry::DrawTriangles);
        mesh.setVertexDataPattern(QSGGeometry::StaticPattern);
        mesh.setIndexDataPattern(QSGGeometry::StaticPattern);
        setGeometry(&mesh);
        setMaterial(&grains);
    }

    void resizeGrid(QSize grid)
    {
        if (grid == dimensions)
            return;
        dimensions = grid;
        const int count = grid.width() * grid.height();
        mesh.allocate(count * 4, count * 6);
        auto *vertex = mesh.vertexDataAsTexturedPoint2D();
        auto *index = mesh.indexDataAsUInt();
        // Each quad has a fixed home cell and four corners. Only uniforms
        // change during playback, even when the preview rate is uncapped.
        for (int i = 0; i < count; ++i) {
            const float x = i % grid.width() + 0.5f;
            const float y = i / grid.width() + 0.5f;
            (vertex++)->set(x, y, -0.5f, -0.5f);
            (vertex++)->set(x, y,  0.5f, -0.5f);
            (vertex++)->set(x, y, -0.5f,  0.5f);
            (vertex++)->set(x, y,  0.5f,  0.5f);
            for (int corner : {0, 1, 2, 2, 1, 3})
                *index++ = 4 * i + corner;
        }
        mesh.markVertexDataDirty();
        mesh.markIndexDataDirty();
        markDirty(DirtyGeometry);
    }

    GrainMaterial grains;
    QSGGeometry mesh;
    QSize dimensions;
};

} // namespace

SandGrains::SandGrains(QQuickItem *parent)
    : QQuickItem(parent)
{
    setFlag(ItemHasContents);
    connect(this, &SandGrains::effectChanged, this, &SandGrains::update);
}

QSGNode *SandGrains::updatePaintNode(QSGNode *old, UpdatePaintNodeData *)
{
    if (!m_old || !m_new || !m_old->isTextureProvider() || !m_new->isTextureProvider()
        || m_grid.isEmpty() || m_grid.width() > 1024 || m_grid.height() > 1024
        || m_grid.width() * m_grid.height() > 160000 || width() <= 0 || height() <= 0) {
        delete old;
        return nullptr;
    }
    auto *node = old ? static_cast<GrainNode *>(old) : new GrainNode;
    node->resizeGrid(m_grid);
    auto &m = node->grains;
    m.frames[0] = m_old->textureProvider();
    m.frames[1] = m_new->textureProvider();
    m.size[0] = width();
    m.size[1] = height();
    m.grid[0] = m_grid.width();
    m.grid[1] = m_grid.height();
    m.style = m_style;
    m.progress = m_progress;
    m.incoming = m_incoming;
    m.sharpen = m_sharpen;
    node->markDirty(QSGNode::DirtyMaterial);
    return node;
}
