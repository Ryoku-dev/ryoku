#include "drmusage.hpp"

#include <QDir>
#include <QFile>
#include <QTemporaryDir>
#include <QTest>

namespace {

const QString Card = QStringLiteral("0000:03:00.0");

void writeDescriptor(const QString& root, int pid, int fd, const QByteArray& fdinfo,
                     const QString& target = QStringLiteral("/dev/dri/renderD128")) {
    const QString base = root + '/' + QString::number(pid);
    QVERIFY(QDir().mkpath(base + "/fd"));
    QVERIFY(QDir().mkpath(base + "/fdinfo"));
    const QString link = base + "/fd/" + QString::number(fd);
    QFile::remove(link);
    QVERIFY(QFile::link(target, link));
    QFile file(base + "/fdinfo/" + QString::number(fd));
    QVERIFY(file.open(QIODevice::WriteOnly));
    file.write(fdinfo);
}

QByteArray i915Client(int id, qint64 renderMs, qint64 videoMs = 0, const QByteArray& device = "0000:03:00.0") {
    return "pos:\t0\ndrm-driver:\ti915\ndrm-client-id:\t" + QByteArray::number(id) + "\ndrm-pdev:\t" + device
        + "\ndrm-engine-render:\t" + QByteArray::number(renderMs * 1000000) + " ns\ndrm-engine-video:\t"
        + QByteArray::number(videoMs * 1000000) + " ns\ndrm-engine-capacity-video:\t2\n";
}

QByteArray xeClient(int id, qint64 cycles, qint64 total) {
    return "drm-driver:\txe\ndrm-client-id:\t" + QByteArray::number(id) + "\ndrm-pdev:\t0000:03:00.0\ndrm-cycles-rcs:\t"
        + QByteArray::number(cycles) + "\ndrm-total-cycles-rcs:\t" + QByteArray::number(total) + "\n";
}

} // namespace

class TestDrmUsage : public QObject {
    Q_OBJECT

private slots:
    void init() {
        m_proc = std::make_unique<QTemporaryDir>();
        QVERIFY(m_proc->isValid());
        qputenv("RYOKU_PROCFS", m_proc->path().toUtf8());
    }
    void cleanup() { qunsetenv("RYOKU_PROCFS"); }

    void addsClientsOnOneEngine() {
        writeDescriptor(root(), 10, 4, i915Client(1, 5000));
        writeDescriptor(root(), 20, 4, i915Client(2, 9000));
        DrmUsage usage(Card);
        double percent = 0.0;
        QVERIFY(!usage.sample(0, percent));

        writeDescriptor(root(), 10, 4, i915Client(1, 5600));
        writeDescriptor(root(), 20, 4, i915Client(2, 9200));
        QVERIFY(usage.sample(2000, percent));
        QCOMPARE(percent, 40.0);
    }

    void countsADuplicatedDescriptorOnce() {
        for (const int fd : {4, 5})
            writeDescriptor(root(), 10, fd, i915Client(1, 0));
        writeDescriptor(root(), 20, 9, i915Client(1, 0));
        DrmUsage usage(Card);
        double percent = 0.0;
        usage.sample(0, percent);
        for (const int fd : {4, 5})
            writeDescriptor(root(), 10, fd, i915Client(1, 300));
        writeDescriptor(root(), 20, 9, i915Client(1, 300));
        QVERIFY(usage.sample(1000, percent));
        QCOMPARE(percent, 30.0);
    }

    void keepsAClientWhenOneOfItsDescriptorsCloses() {
        for (const int closed : {4, 5}) {
            for (const int fd : {4, 5})
                writeDescriptor(root(), 10, fd, i915Client(1, 0));
            DrmUsage usage(Card);
            double percent = 0.0;
            usage.sample(0, percent);
            const QString name = QString::number(closed);
            QVERIFY(QFile::remove(root() + "/10/fd/" + name));
            QVERIFY(QFile::remove(root() + "/10/fdinfo/" + name));
            writeDescriptor(root(), 10, 9 - closed, i915Client(1, 300));
            QVERIFY(usage.sample(1000, percent));
            QCOMPARE(percent, 30.0);
        }
    }

    void reportsTheBusiestEngineByCapacity() {
        writeDescriptor(root(), 10, 4, i915Client(1, 0, 0));
        DrmUsage usage(Card);
        double percent = 0.0;
        usage.sample(0, percent);
        writeDescriptor(root(), 10, 4, i915Client(1, 100, 1000));
        QVERIFY(usage.sample(1000, percent));
        QCOMPARE(percent, 50.0);
    }

    void readsXeCycles() {
        writeDescriptor(root(), 10, 4, xeClient(1, 100, 1000));
        DrmUsage usage(Card);
        double percent = 0.0;
        usage.sample(0, percent);
        writeDescriptor(root(), 10, 4, xeClient(1, 350, 2000));
        QVERIFY(usage.sample(1000, percent));
        QCOMPARE(percent, 25.0);
    }

    void ignoresOtherCardsAndOtherFiles() {
        writeDescriptor(root(), 10, 4, i915Client(1, 0));
        writeDescriptor(root(), 20, 4, i915Client(2, 0, 0, "0000:00:02.0"));
        writeDescriptor(root(), 30, 4, i915Client(3, 0), QStringLiteral("/tmp/other"));
        DrmUsage usage(Card);
        double percent = 0.0;
        usage.sample(0, percent);
        writeDescriptor(root(), 10, 4, i915Client(1, 100));
        writeDescriptor(root(), 20, 4, i915Client(2, 900, 0, "0000:00:02.0"));
        writeDescriptor(root(), 30, 4, i915Client(3, 900), QStringLiteral("/tmp/other"));
        QVERIFY(usage.sample(1000, percent));
        QCOMPARE(percent, 10.0);
    }

    void holdsACounterThatStepsBack() {
        writeDescriptor(root(), 10, 4, i915Client(1, 1000));
        DrmUsage usage(Card);
        double percent = 0.0;
        usage.sample(0, percent);
        writeDescriptor(root(), 10, 4, i915Client(1, 900));
        QVERIFY(usage.sample(1000, percent));
        QCOMPARE(percent, 0.0);
        writeDescriptor(root(), 10, 4, i915Client(1, 1200));
        QVERIFY(usage.sample(2000, percent));
        QCOMPARE(percent, 20.0);
    }

    void keepsTheReadingBetweenScans() {
        writeDescriptor(root(), 10, 4, i915Client(1, 0));
        DrmUsage usage(Card);
        double percent = 0.0;
        usage.sample(0, percent);
        writeDescriptor(root(), 10, 4, i915Client(1, 500));
        QVERIFY(usage.sample(1000, percent));
        writeDescriptor(root(), 10, 4, i915Client(1, 900));
        QVERIFY(usage.sample(1250, percent));
        QCOMPARE(percent, 50.0);
    }

    void findsNewClientsAndForgetsClosedOnes() {
        writeDescriptor(root(), 10, 4, i915Client(1, 0));
        DrmUsage usage(Card);
        double percent = 0.0;
        usage.sample(0, percent);
        QVERIFY(QDir(root() + "/10").removeRecursively());
        writeDescriptor(root(), 20, 4, i915Client(2, 0));
        usage.sample(5000, percent);
        writeDescriptor(root(), 20, 4, i915Client(2, 700));
        QVERIFY(usage.sample(6000, percent));
        QCOMPARE(percent, 70.0);
    }

    void staysUnavailableWithoutClients() {
        DrmUsage usage(Card);
        double percent = 0.0;
        QVERIFY(!usage.sample(0, percent));
        QVERIFY(!usage.sample(1000, percent));
        QVERIFY(!DrmUsage().sample(0, percent));
    }

    // A driver may name its clients and not count their work: that is no
    // reading, not an idle GPU.
    void staysUnavailableWithoutEngineCounters() {
        const QByteArray client = "drm-driver:\ti915\ndrm-client-id:\t1\ndrm-pdev:\t0000:03:00.0\n";
        for (const QByteArray& engines : {QByteArray(), QByteArray("drm-engine-capacity-video:\t2\n"),
                                          QByteArray("drm-cycles-rcs:\t100\n"),
                                          QByteArray("drm-total-cycles-rcs:\t100\n")}) {
            writeDescriptor(root(), 10, 4, client + engines);
            DrmUsage usage(Card);
            double percent = 0.0;
            QVERIFY(!usage.sample(0, percent));
            QVERIFY2(!usage.sample(1000, percent), engines.constData());
        }
    }

private:
    QString root() const { return m_proc->path(); }
    std::unique_ptr<QTemporaryDir> m_proc;
};

QTEST_GUILESS_MAIN(TestDrmUsage)
#include "tst_drmusage.moc"
