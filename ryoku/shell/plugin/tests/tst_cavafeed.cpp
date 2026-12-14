#include "cavafeed.hpp"

#include <QFile>
#include <QTemporaryDir>
#include <QTest>

#include <algorithm>

// A fake cava on PATH: ten frames of music, then one frame repeated for ever,
// which is what cava 1.0.0 sends once its PipeWire stream is paused mid-sound.
class TestCavaFeed : public QObject {
    Q_OBJECT

private slots:
    void aStuckFrameFallsFlat() {
        QTemporaryDir bin;
        QFile cava(bin.filePath(QStringLiteral("cava")));
        QVERIFY(cava.open(QIODevice::WriteOnly));
        cava.write("#!/bin/bash\n"
                   "i=0\n"
                   "while sleep 0.03; do\n"
                   "  ((i < 10)) && i=$((i + 1))\n"
                   "  for b in 1 2 3 4; do printf \"\\\\x0$((i % 10))\\\\x40\"; done\n"
                   "done\n");
        cava.close();
        cava.setPermissions(QFile::ReadOwner | QFile::WriteOwner | QFile::ExeOwner);
        qputenv("PATH", bin.path().toLocal8Bit() + ":" + qgetenv("PATH"));
        qputenv("XDG_RUNTIME_DIR", bin.path().toLocal8Bit());

        CavaFeed feed;
        feed.setBars(4);
        feed.setActive(true);
        const auto peak = [&] {
            const auto levels = feed.levels();
            return *std::max_element(levels.begin(), levels.end());
        };
        QTRY_VERIFY_WITH_TIMEOUT(peak() > 0.1, 3000);
        QVERIFY(!feed.silent());
        QTRY_COMPARE_WITH_TIMEOUT(peak(), 0.0, 2000);
        QTRY_VERIFY_WITH_TIMEOUT(feed.silent(), 2000);
    }
};

QTEST_GUILESS_MAIN(TestCavaFeed)
#include "tst_cavafeed.moc"
