#pragma once

#include <QPointer>
#include <QQuickItem>
#include <QtQml/qqmlregistration.h>

// The two frame providers belong to the reveal. No per-grain QML items or
// readback of the full-screen textures are needed.
class SandGrains : public QQuickItem
{
    Q_OBJECT
    QML_ELEMENT
    Q_PROPERTY(QQuickItem *oldFrame MEMBER m_old NOTIFY effectChanged)
    Q_PROPERTY(QQuickItem *newFrame MEMBER m_new NOTIFY effectChanged)
    Q_PROPERTY(QSize grid MEMBER m_grid NOTIFY effectChanged)
    Q_PROPERTY(int style MEMBER m_style NOTIFY effectChanged)
    Q_PROPERTY(float progress MEMBER m_progress NOTIFY effectChanged)
    Q_PROPERTY(bool incoming MEMBER m_incoming NOTIFY effectChanged)
    Q_PROPERTY(bool sharpen MEMBER m_sharpen NOTIFY effectChanged)

public:
    explicit SandGrains(QQuickItem *parent = nullptr);

Q_SIGNALS:
    void effectChanged();

protected:
    QSGNode *updatePaintNode(QSGNode *, UpdatePaintNodeData *) override;

private:
    QPointer<QQuickItem> m_old;
    QPointer<QQuickItem> m_new;
    QSize m_grid;
    int m_style = 0;
    float m_progress = 0;
    bool m_incoming = false;
    bool m_sharpen = false;
};
