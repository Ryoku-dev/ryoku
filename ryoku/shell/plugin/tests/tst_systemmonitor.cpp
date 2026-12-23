#include "systemmonitor.hpp"

#include <QDir>
#include <QElapsedTimer>
#include <QFile>
#include <QTemporaryDir>
#include <QTest>
#include <QTimer>
#include <QVariantMap>

namespace {

void writeFile(const QString& path, const QByteArray& text) {
    QDir().mkpath(QFileInfo(path).absolutePath());
    QFile file(path);
    QVERIFY(file.open(QIODevice::WriteOnly));
    file.write(text);
}

// A hybrid laptop: card0 is the integrated GPU driving the panel, card1 an
// idle discrete one with its own VRAM.
void writeHybridDrm(const QString& root) {
    writeFile(root + "/card0/device/uevent", "DRIVER=amdgpu\nPCI_SLOT_NAME=0000:06:00.0\n");
    writeFile(root + "/card0/device/gpu_busy_percent", "10\n");
    writeFile(root + "/card0-eDP-1/status", "connected\n");
    writeFile(root + "/card0-eDP-1/enabled", "enabled\n");
    writeFile(root + "/card1/device/uevent", "DRIVER=amdgpu\nPCI_SLOT_NAME=0000:03:00.0\n");
    writeFile(root + "/card1/device/gpu_busy_percent", "50\n");
    writeFile(root + "/card1/device/mem_info_vram_total", "8589934592\n");
    writeFile(root + "/card1/device/mem_info_vis_vram_total", "268435456\n");
}

} // namespace

class TestSystemMonitor : public QObject {
    Q_OBJECT

private slots:
    // Reading a sleeping discrete GPU keeps it awake, so only a view that
    // shows every GPU (allGpus) may sample more than the preferred one.
    void samplesOtherGpusOnlyWhenAsked() {
        QTemporaryDir drm;
        QVERIFY(drm.isValid());
        writeHybridDrm(drm.path());
        qputenv("RYOKU_SYSFS_DRM", drm.path().toUtf8());

        SystemMonitor monitor;
        monitor.setSamplePeriodMs(100);
        QVERIFY(!monitor.allGpus());
        monitor.setActive(true);

        QTRY_COMPARE_WITH_TIMEOUT(monitor.gpus().size(), 1, 5000);
        const QVariantMap preferred = monitor.gpus().front().toMap();
        QCOMPARE(preferred.value("id").toString(), QStringLiteral("0000:06:00.0"));
        QCOMPARE(preferred.value("preferred").toBool(), true);
        QTest::qWait(400);
        QCOMPARE(monitor.gpus().size(), 1);

        monitor.setAllGpus(true);
        QTRY_COMPARE_WITH_TIMEOUT(monitor.gpus().size(), 2, 5000);

        monitor.setAllGpus(false);
        QTRY_COMPARE_WITH_TIMEOUT(monitor.gpus().size(), 1, 5000);
        monitor.setActive(false);
        qunsetenv("RYOKU_SYSFS_DRM");
    }

    // i915 only counts the time the GPU slept: usage is the rest (#1249).
    void readsI915UsageFromItsSleep() {
        QTemporaryDir drm;
        QVERIFY(drm.isValid());
        const QString counter = drm.path() + "/card0/gt/gt0/rc6_residency_ms";
        writeFile(drm.path() + "/card0/device/uevent", "DRIVER=i915\nPCI_SLOT_NAME=0000:00:02.0\n");
        writeFile(counter, "5000\n");
        qputenv("RYOKU_SYSFS_DRM", drm.path().toUtf8());
        // No clients to read, or the GPU of the machine running this answers.
        qputenv("RYOKU_PROCFS", (drm.path() + "/proc").toUtf8());

        SystemMonitor monitor;
        monitor.setSamplePeriodMs(100);
        monitor.setActive(true);
        const auto gpu = [&] { return monitor.gpus().isEmpty() ? QVariantMap() : monitor.gpus().front().toMap(); };
        // The counter stands still, so the GPU is busy all the time.
        QTRY_VERIFY_WITH_TIMEOUT(gpu().value("available").toBool() && gpu().value("percent").toDouble() > 99.0, 5000);

        // It counts as fast as the clock, so the GPU sleeps.
        QElapsedTimer clock;
        clock.start();
        QTimer tick;
        connect(&tick, &QTimer::timeout, this,
                [&] { writeFile(counter, QByteArray::number(5000 + clock.elapsed()) + '\n'); });
        tick.start(5);
        QTRY_VERIFY_WITH_TIMEOUT(gpu().value("available").toBool() && gpu().value("percent").toDouble() < 40.0, 5000);
        monitor.setActive(false);
        qunsetenv("RYOKU_SYSFS_DRM");
        qunsetenv("RYOKU_PROCFS");
    }

    // An Arc driving a desktop hardly ever sleeps, idle or not: the engine time
    // of its clients wins over the sleep counter.
    void prefersEngineTimeToSleep() {
        QTemporaryDir root;
        QVERIFY(root.isValid());
        const QString card = root.path() + "/drm/card0";
        const QString process = root.path() + "/proc/100";
        writeFile(card + "/device/uevent", "DRIVER=i915\nPCI_SLOT_NAME=0000:03:00.0\n");
        writeFile(card + "/gt/gt0/rc6_residency_ms", "5000\n");
        writeFile(process + "/fdinfo/3",
                  "drm-pdev:\t0000:03:00.0\ndrm-client-id:\t7\ndrm-engine-render:\t1000 ns\n");
        QVERIFY(QDir().mkpath(process + "/fd"));
        QVERIFY(QFile::link("/dev/dri/renderD128", process + "/fd/3"));
        qputenv("RYOKU_SYSFS_DRM", (root.path() + "/drm").toUtf8());
        qputenv("RYOKU_PROCFS", (root.path() + "/proc").toUtf8());

        SystemMonitor monitor;
        monitor.setSamplePeriodMs(100);
        monitor.setActive(true);
        QTRY_VERIFY_WITH_TIMEOUT(monitor.gpuAvailable() && monitor.gpuPercent() < 1.0, 5000);
        monitor.setActive(false);
        qunsetenv("RYOKU_SYSFS_DRM");
        qunsetenv("RYOKU_PROCFS");
    }

    // Intel cards count energy and have no power reading.
    void readsPowerFromAnEnergyCounter() {
        QTemporaryDir drm;
        QVERIFY(drm.isValid());
        const QString card = drm.path() + "/card0/device";
        const QString energy = card + "/hwmon/hwmon1/energy1_input";
        writeFile(card + "/uevent", "DRIVER=i915\nPCI_SLOT_NAME=0000:03:00.0\n");
        writeFile(energy, "1000000\n");
        qputenv("RYOKU_SYSFS_DRM", drm.path().toUtf8());

        SystemMonitor monitor;
        monitor.setSamplePeriodMs(100);
        monitor.setActive(true);
        QTRY_COMPARE_WITH_TIMEOUT(monitor.gpus().size(), 1, 5000);
        QCOMPARE(monitor.gpuPowerWatts(), 0.0);

        writeFile(energy, "41000000\n");
        QTRY_VERIFY_WITH_TIMEOUT(monitor.gpuPowerWatts() > 0.0, 5000);
        QVERIFY2(monitor.gpuPowerWatts() < 45.0, qPrintable(QString::number(monitor.gpuPowerWatts())));
        monitor.setActive(false);
        qunsetenv("RYOKU_SYSFS_DRM");
    }
};

QTEST_GUILESS_MAIN(TestSystemMonitor)
#include "tst_systemmonitor.moc"
