#include "systemmonitor.hpp"

#include <QDir>
#include <QFile>
#include <QTemporaryDir>
#include <QTest>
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
};

QTEST_GUILESS_MAIN(TestSystemMonitor)
#include "tst_systemmonitor.moc"
