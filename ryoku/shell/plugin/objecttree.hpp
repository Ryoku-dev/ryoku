#pragma once

#include <QList>
#include <QObject>
#include <qqmlregistration.h>

// An object's QObject children, for a walk from QML: Quickshell's Scope
// only appends to its child list, so the shell could not find its own
// windows to number them for voice control.
class ObjectTree : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_SINGLETON

public:
    using QObject::QObject;

    Q_INVOKABLE QList<QObject*> childrenOf(QObject* object) const {
        return object ? object->children() : QList<QObject*>();
    }
};
