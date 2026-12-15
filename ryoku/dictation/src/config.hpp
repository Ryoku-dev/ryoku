#pragma once

#include <string>

namespace ryoku {

// The dictation settings, read from ~/.config/ryoku/dictation.conf.
//
// A flat key=value file, like keysounds: the daemon is the only writer of the
// meaning, the Hub edits the same keys, and a missing file simply means the
// defaults below. Nothing here is a compositor or shell concept.
struct Config {
    bool enabled = false;
    std::string model;
    // auto | cpu | gpu. gpu refuses to fall back silently: a user who asked for
    // the GPU must hear that the backend is missing, not feel a slow CPU.
    std::string device = "auto";
    // Microphone node to record from. Empty is the session default, which is
    // what almost everyone wants; naming one pins dictation to that device.
    std::string source;
    // Empty lets the model detect the language (Parakeet v2 is English-only and
    // ignores it; v3/ultra use it as a hint).
    std::string language;
    // paste (clipboard + Ctrl+V) or type (synthesised keystrokes).
    std::string mode = "paste";
    // local, or a hosted model that writes the words down instead:
    // openai, groq, xai or elevenlabs, through `ryoku agent speech`, which
    // holds the key. Live text and the wake word stay on this computer.
    std::string stt = "local";
    int maxDurationSecs = 120;
    // Stop on its own after this much silence, once something was said.
    // 0 keeps recording until the key is tapped again.
    int silenceMs = 1500;
    int silenceDb = -45;
    int typeDelayMs = 2;
    // Unmap the model after the daemon has been idle this long.
    int idleUnloadSecs = 90;
    // Voice typing turns "comma" or "new line" into the mark, as easyspeak's
    // dictation does. Off by default: "period" and "colon" are words too.
    bool spokenPunctuation = false;

    static Config load();
    static std::string path();

    static std::string systemModel();
    static std::string userModelDir();
    static std::string resolveModel(const Config& config);

    static const char* sourceKey();
    static std::string socketPath();
};

// Why a recording ends on its own. noSpeechMs > 0 gives up on a capture
// nobody spoke into, so a follow-up listen closes the microphone by itself.
enum class AutoStop { None, MaxDuration, Silence, NoSpeech };
AutoStop autoStop(const Config& config, long long elapsedMs, long long silentMs, bool hadSpeech,
                  int noSpeechMs);

// Whether a level reading is a voice. The room's own level becomes the floor
// (it drops to a quieter reading at once and climbs 1 dB/s), and a voice is
// 8 dB above it, and above silence_db, for 120 ms. A fixed gate took a hissy
// microphone's floor for speech, so captures never ended.
struct VoiceGate {
    float floor = 1.0f;
    int loudMs = 0;
    bool hear(float rms, int tickMs, int minDb);
};

// Whether to read the audio so far again for live text. Once speech started,
// at most every 800 ms and never busier than half the time; a pass slower
// than 700 ms ends live text for that recording, so a slow CPU only waits.
bool partialDue(long long sinceLastMs, long long lastCostMs, bool hadSpeech);

// What one voice typing utterance does with spoken punctuation on: text to
// type with the marks in place, or, said on its own, a key ("backspace
// three", "enter"), "scratch that", or nothing ("stop dictation").
struct Spoken {
    std::string text;
    std::string key;
    int count = 0;
    bool scratch = false;
};
Spoken readSpoken(const std::string& said);

} // namespace ryoku
