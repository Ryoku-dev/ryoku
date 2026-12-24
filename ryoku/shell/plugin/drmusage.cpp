#include "drmusage.hpp"

#include <QFile>

#include <algorithm>
#include <array>
#include <climits>
#include <memory>
#include <utility>

#include <dirent.h>
#include <fcntl.h>
#include <unistd.h>

namespace {

// Faster callers get the last answer again.
constexpr qint64 ScanIntervalMs = 1000;
// Finding the clients means walking every open file of every process, tens of
// milliseconds of CPU, so between walks only the known clients are read.
constexpr qint64 WalkIntervalMs = 5000;

struct DirectoryCloser {
    void operator()(DIR* directory) const { closedir(directory); }
};
using Directory = std::unique_ptr<DIR, DirectoryCloser>;

// Tests point RYOKU_PROCFS at a fake tree.
QByteArray procPath() {
    const QByteArray path = qgetenv("RYOKU_PROCFS");
    return path.isEmpty() ? QByteArrayLiteral("/proc") : path;
}

bool isNumeric(const char* name) {
    return *name != '\0' && std::all_of(name, name + qstrlen(name), [](char c) { return c >= '0' && c <= '9'; });
}

bool isDrmDescriptor(int directory, const char* name) {
    std::array<char, PATH_MAX> target{};
    const ssize_t length = readlinkat(directory, name, target.data(), target.size());
    return length > 0 && QByteArrayView(target.data(), length).startsWith("/dev/dri/");
}

} // namespace

DrmUsage::DrmUsage(QString pciAddress) : m_pciAddress(pciAddress.toLatin1()) {}

void DrmUsage::reset() {
    m_previous.clear();
    m_clientPaths.clear();
    m_stampMs = -1;
    m_walkStampMs = -1;
    m_percent = 0.0;
    m_available = false;
}

bool DrmUsage::sample(qint64 nowMs, double& percent) {
    if (m_pciAddress.isEmpty())
        return false;
    if (m_stampMs < 0 || nowMs - m_stampMs >= ScanIntervalMs) {
        const bool walk = m_walkStampMs < 0 || nowMs - m_walkStampMs >= WalkIntervalMs;
        if (walk)
            m_walkStampMs = nowMs;
        Clients current = walk ? walkProcesses() : readKnownClients();
        if (m_stampMs >= 0) {
            const double elapsedNs = static_cast<double>(nowMs - m_stampMs) * 1000000.0;
            QHash<QByteArray, double> load;
            for (auto client = current.begin(); client != current.end(); ++client) {
                const auto before = m_previous.constFind(client.key());
                if (before == m_previous.cend())
                    continue;
                for (auto engine = client->begin(); engine != client->end(); ++engine) {
                    const Engine old = before->value(engine.key());
                    // The kernel lets a counter step back for a moment and asks
                    // readers to hold the larger value until it catches up.
                    engine->busy = std::max(engine->busy, old.busy);
                    engine->total = std::max(engine->total, old.total);
                    const double span = engine->cycles ? static_cast<double>(engine->total - old.total) : elapsedNs;
                    if (span > 0.0)
                        load[engine.key()] += static_cast<double>(engine->busy - old.busy) / span
                            / static_cast<double>(engine->capacity);
                }
            }
            double busiest = 0.0;
            for (const double share : std::as_const(load))
                busiest = std::max(busiest, share);
            m_percent = std::clamp(busiest * 100.0, 0.0, 100.0);
            m_available = !current.isEmpty();
        }
        m_previous = std::move(current);
        m_stampMs = nowMs;
    }
    percent = m_percent;
    return m_available;
}

DrmUsage::Clients DrmUsage::walkProcesses() {
    Clients clients;
    m_clientPaths.clear();
    const QByteArray root = procPath();
    const Directory processes(opendir(root.constData()));
    if (!processes)
        return clients;
    while (const dirent* process = readdir(processes.get())) {
        if (!isNumeric(process->d_name))
            continue;
        const QByteArray base = root + '/' + process->d_name;
        const Directory descriptors(opendir((base + "/fd").constData()));
        if (!descriptors)
            continue;
        while (const dirent* descriptor = readdir(descriptors.get())) {
            if (!isNumeric(descriptor->d_name) || !isDrmDescriptor(dirfd(descriptors.get()), descriptor->d_name))
                continue;
            const QString path = QFile::decodeName(base + "/fdinfo/" + descriptor->d_name);
            if (readClient(path, clients))
                m_clientPaths.append(path);
        }
    }
    return clients;
}

DrmUsage::Clients DrmUsage::readKnownClients() const {
    Clients clients;
    for (const QString& path : m_clientPaths)
        readClient(path, clients);
    return clients;
}

// True for a descriptor worth reading again. Duplicates count once and are all
// kept, because any of them may close before the client does.
bool DrmUsage::readClient(const QString& path, Clients& clients) const {
    QFile file(path);
    if (!file.open(QIODevice::ReadOnly))
        return false;
    const QByteArray fdinfo = file.readAll();
    QByteArray id;
    QByteArray device;
    Engines engines;
    for (const QByteArray& line : fdinfo.split('\n')) {
        const qsizetype colon = line.indexOf(':');
        if (colon < 0 || !line.startsWith("drm-"))
            continue;
        const QByteArray key = line.first(colon);
        const QByteArray value = line.sliced(colon + 1).trimmed();
        const quint64 number = value.split(' ').constFirst().toULongLong();
        if (key == "drm-client-id")
            id = value;
        else if (key == "drm-pdev")
            device = value;
        else if (key.startsWith("drm-engine-capacity-"))
            engines[key.sliced(20)].capacity = std::max<quint64>(1, number);
        else if (key.startsWith("drm-engine-")) {
            Engine& engine = engines[key.sliced(11)];
            engine.busy = number;
            engine.nanoseconds = true;
        } else if (key.startsWith("drm-total-cycles-"))
            engines[key.sliced(17)].total = number;
        else if (key.startsWith("drm-cycles-")) {
            Engine& engine = engines[key.sliced(11)];
            engine.busy = number;
            engine.cycles = true;
        }
    }
    engines.removeIf([](const Engines::iterator& engine) {
        return engine->cycles ? engine->total == 0 : !engine->nanoseconds;
    });
    if (id.isEmpty() || device != m_pciAddress || engines.isEmpty())
        return false;
    if (!clients.contains(id))
        clients.insert(id, engines);
    return true;
}
