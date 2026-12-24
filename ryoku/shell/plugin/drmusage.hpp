#pragma once

#include <QByteArray>
#include <QHash>
#include <QString>
#include <QStringList>

// Busy share of one GPU from the per-client engine counters in
// /proc/<pid>/fdinfo, for drivers with no busy percentage in sysfs (i915, xe).
// It covers the processes this user may read, compositor included.
class DrmUsage {
public:
    explicit DrmUsage(QString pciAddress = {});

    // False until two scans at least a second apart have been compared.
    bool sample(qint64 nowMs, double& percent);
    void reset();

private:
    struct Engine {
        quint64 busy = 0;
        quint64 total = 0;
        quint64 capacity = 1;
        bool cycles = false;
        bool nanoseconds = false;
    };
    using Engines = QHash<QByteArray, Engine>;
    using Clients = QHash<QByteArray, Engines>;

    Clients walkProcesses();
    Clients readKnownClients() const;
    bool readClient(const QString& path, Clients& clients) const;

    QByteArray m_pciAddress;
    Clients m_previous;
    QStringList m_clientPaths;
    qint64 m_stampMs = -1;
    qint64 m_walkStampMs = -1;
    double m_percent = 0.0;
    bool m_available = false;
};
