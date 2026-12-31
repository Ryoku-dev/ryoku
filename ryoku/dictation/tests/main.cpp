// Unit tests for the parts of ryoku-dictate that do not need a microphone, a
// display or a model: settings parsing, UTF-8, the keymap we upload, and WAV
// reading. The engine is proved by `--selftest` against a real clip, which the
// package's behaviour test drives.

#include "config.hpp"
#include "insert.hpp"
#include "peel_text.hpp"
#include "tinyasr_json.hpp"
#include "wav.hpp"

#include <cmath>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <fstream>
#include <string>
#include <vector>

#include <xkbcommon/xkbcommon.h>

namespace {

int failures = 0;

void check(bool ok, const char* what) {
    if (ok) {
        std::printf("ok   %s\n", what);
        return;
    }
    std::printf("FAIL %s\n", what);
    failures++;
}

void writeFile(const std::string& path, const std::string& body) {
    std::ofstream file(path);
    file << body;
}

void testConfig() {
    const char* home = "/tmp/ryoku-dictate-test";
    ::setenv("XDG_CONFIG_HOME", home, 1);
    ::setenv("HOME", home, 1);
    ::system("mkdir -p /tmp/ryoku-dictate-test/ryoku");

    writeFile(std::string(home) + "/ryoku/dictation.conf",
              "# a comment\n"
              "enabled=false\n"
              "device=gpu\n"
              "mode=type\n"
              "language=de\n"
              "max_duration_secs=9999\n"
              "silence_ms=-4\n"
              "silence_db=-60\n"
              "type_delay_ms=7\n"
              "spoken_punctuation=true\n"
              "nonsense=ignored\n");

    const auto config = ryoku::Config::load();
    check(!config.enabled, "enabled=false is read");
    check(config.device == "gpu", "device=gpu is read");
    check(config.mode == "type", "mode=type is read");
    check(config.language == "de", "language is read");
    check(config.maxDurationSecs == 120, "out-of-range duration keeps the default");
    check(config.silenceMs == 1500, "negative silence keeps the default");
    check(config.silenceDb == -60, "silence_db is read");
    check(config.typeDelayMs == 7, "type_delay_ms is read");
    check(config.spokenPunctuation, "spoken_punctuation is read");

    // An unknown device falls back rather than making the file unusable.
    writeFile(std::string(home) + "/ryoku/dictation.conf", "device=quantum\nmode=sing\n");
    const auto fallback = ryoku::Config::load();
    check(fallback.device == "auto", "an unknown device keeps auto");
    check(fallback.mode == "paste", "an unknown mode keeps paste");
    check(!fallback.enabled, "an omitted enabled key requires opt-in");

    writeFile(std::string(home) + "/ryoku/dictation.conf", "enabled=true\n");
    check(ryoku::Config::load().enabled, "an explicit opt-in survives loading");

    std::remove((std::string(home) + "/ryoku/dictation.conf").c_str());
    const auto defaults = ryoku::Config::load();
    check(!defaults.enabled, "a missing configuration requires opt-in");
}

void testUtf8() {
    const auto plain = ryoku::utf8Codepoints("Hello, world.");
    check(plain.size() == 13, "ascii has one code point per byte");
    check(plain[0] == 'H', "first ascii byte");

    const auto accents = ryoku::utf8Codepoints("café — ok");
    check(accents.size() == 9, "multi-byte code points count once");
    check(accents[3] == 0xE9, "é decodes to U+00E9");
    check(accents[5] == 0x2014, "em dash decodes");

    const auto control = ryoku::utf8Codepoints(std::string("ab\x01" "c\n"));
    check(control.size() == 4, "control bytes are dropped, newline kept");

    const auto truncated = ryoku::utf8Codepoints(std::string("ok\xE2\x82"));
    check(truncated.size() == 2, "a truncated sequence is dropped");

    check(ryoku::keysymName('a') == "U0061", "ascii keysym name");
    check(ryoku::keysymName(0x00E9) == "U00E9", "accented keysym name");
    check(ryoku::keysymName('\n') == "Return", "newline maps to Return");
    check(ryoku::keysymName(' ') == "space", "space keeps its name");
}

void testTinyAsrJson() {
    std::string text;
    check(ryoku::appendTinyAsrWords(
              R"({"words":[{"text":"hello"},{"text":"world","join":true}]})", text),
          "TinyASR words parse");
    check(text == "helloworld", "TinyASR join flag omits the word separator");

    text.clear();
    check(ryoku::appendTinyAsrWords(R"({"text":"\ud83d\ude00"})", text),
          "TinyASR surrogate pair parses");
    check(text == "😀", "TinyASR surrogate pair becomes UTF-8");

    text.clear();
    check(!ryoku::appendTinyAsrWords(R"({"text":"\ud83d"})", text),
          "TinyASR rejects an unpaired high surrogate");
    text.clear();
    check(!ryoku::appendTinyAsrWords(R"({"text":"\ude00"})", text),
          "TinyASR rejects an unpaired low surrogate");
    text.clear();
    check(!ryoku::appendTinyAsrWords(R"({"text":"\ud83d\u0041"})", text),
          "TinyASR rejects a non-low surrogate pair");
}

void testPeelText() {
    check(ryoku::tidyPeelText("hey <cap> peel <cap> <,> listen <upp>") ==
              "Hey Peel, LISTEN",
          "Peel marker tokens become cased and punctuated text");
    check(ryoku::tidyPeelText("a <unk> b <.>") == "a b.",
          "Peel unknown-token markers are omitted");
    check(ryoku::tidyPeelText("he<cap> hoped dinner<,> turnips<cap>") ==
              "He hoped dinner, Turnips",
          "attached Peel markers are removed and applied");
}

void testKeymap() {
    const auto keymap = ryoku::buildKeymap({{9, "U0061"}, {10, "U0062"}});
    // A keymap the engine can actually compile is the real contract.
    struct xkb_context* context = xkb_context_new(XKB_CONTEXT_NO_FLAGS);
    struct xkb_keymap* compiled =
        xkb_keymap_new_from_string(context, keymap.c_str(), XKB_KEYMAP_FORMAT_TEXT_V1,
                                   XKB_KEYMAP_COMPILE_NO_FLAGS);
    check(compiled != nullptr, "xkbcommon compiles the keymap");
    if (!compiled) {
        xkb_context_unref(context);
        return;
    }
    struct xkb_state* state = xkb_state_new(compiled);
    check(xkb_state_key_get_one_sym(state, 17) == 'a', "uploaded keymap types a");
    check(xkb_state_key_get_one_sym(state, 18) == 'b', "uploaded keymap types b");
    xkb_state_unref(state);
    xkb_keymap_unref(compiled);
    xkb_context_unref(context);
}

void testSeatKeymap() {
    auto* context = xkb_context_new(XKB_CONTEXT_NO_FLAGS);
    for (const char* layout : {"us", "de"}) {
        xkb_rule_names names{"evdev", "pc105", layout, "", ""};
        auto* keymap = xkb_keymap_new_from_names(context, &names, XKB_KEYMAP_COMPILE_NO_FLAGS);
        check(keymap != nullptr, "seat layout compiles");
        if (!keymap)
            continue;
        auto* state = xkb_state_new(keymap);
        std::vector<uint32_t> characters{'a', 'A', 'y', 'Y', 'z', 'Z', ' ', '!', '@', '1'};
        if (std::strcmp(layout, "de") == 0)
            characters.insert(characters.end(), {0x00E4, 0x20AC});
        for (const auto character : characters) {
            ryoku::KeyStroke stroke;
            const bool found = ryoku::keyStrokeFor(keymap, character, stroke);
            check(found, "text has a stroke in the seat layout");
            if (!found)
                continue;
            xkb_state_update_mask(state, stroke.modifiers, 0, 0, 0, 0, stroke.group);
            check(xkb_state_key_get_utf32(state, stroke.evdev + 8) == character,
                  "physical stroke produces the requested character");
        }
        ryoku::KeyStroke unsupported;
        check(!ryoku::keyStrokeFor(keymap, 0x1F600, unsupported),
              "a character outside the seat layout needs Unicode insertion");
        xkb_state_unref(state);
        xkb_keymap_unref(keymap);
    }
    xkb_context_unref(context);
}

void writeTinyWav(const std::string& path, int rate, int channels, int frames) {
    std::ofstream file(path, std::ios::binary);
    const int dataBytes = frames * channels * 2;
    auto put32 = [&](int value) {
        char bytes[4] = {char(value & 0xFF), char((value >> 8) & 0xFF),
                         char((value >> 16) & 0xFF), char((value >> 24) & 0xFF)};
        file.write(bytes, 4);
    };
    auto put16 = [&](int value) {
        char bytes[2] = {char(value & 0xFF), char((value >> 8) & 0xFF)};
        file.write(bytes, 2);
    };
    file.write("RIFF", 4);
    put32(36 + dataBytes);
    file.write("WAVE", 4);
    file.write("fmt ", 4);
    put32(16);
    put16(1);
    put16(channels);
    put32(rate);
    put32(rate * channels * 2);
    put16(channels * 2);
    put16(16);
    file.write("data", 4);
    put32(dataBytes);
    for (int i = 0; i < frames; i++) {
        for (int ch = 0; ch < channels; ch++)
            put16(ch == 0 ? 16384 : 0);
    }
}

void testWav() {
    const std::string path = "/tmp/ryoku-dictate-test/stereo48k.wav";
    writeTinyWav(path, 48000, 2, 4800); // 0.1 s
    std::vector<float> pcm;
    std::string error;
    check(ryoku::readWav16k(path, pcm, error), "a 48 kHz stereo WAV reads");
    check(std::abs(int(pcm.size()) - 1600) <= 1, "it resamples to 16 kHz");
    check(!pcm.empty() && pcm[0] > 0.2f && pcm[0] < 0.3f, "it downmixes stereo to mono (left 0.5, right 0 averaged)");

    std::string bad;
    check(!ryoku::readWav16k("/tmp/ryoku-dictate-test/nope.wav", pcm, bad),
          "a missing file fails");
}

} // namespace

void testAutoStop() {
    using ryoku::AutoStop;
    ryoku::Config config;
    config.maxDurationSecs = 120;
    config.silenceMs = 1500;
    check(ryoku::autoStop(config, 500, 500, false, 0) == AutoStop::None, "a fresh recording keeps going");
    check(ryoku::autoStop(config, 60000, 60000, false, 0) == AutoStop::None,
          "without a give-up time, a quiet recording waits for the key");
    check(ryoku::autoStop(config, 5000, 5000, false, 5000) == AutoStop::NoSpeech,
          "a follow-up nobody speaks into gives up");
    check(ryoku::autoStop(config, 5000, 200, true, 5000) == AutoStop::None,
          "speech cancels the give-up time");
    check(ryoku::autoStop(config, 9000, 1500, true, 5000) == AutoStop::Silence,
          "silence after speech ends the recording");
    check(ryoku::autoStop(config, 120000, 0, true, 0) == AutoStop::MaxDuration, "the length limit wins");
    config.silenceMs = 0;
    check(ryoku::autoStop(config, 9000, 9000, true, 0) == AutoStop::None, "silence_ms=0 never auto-stops");
}

float rmsAt(float db) { return std::pow(10.0f, db / 20.0f); }

// `ticks` level readings 40 ms apart; whether any of them counted as a voice
bool heardAny(ryoku::VoiceGate& gate, float db, int ticks) {
    bool any = false;
    for (int i = 0; i < ticks; i++)
        any = gate.hear(rmsAt(db), 40, -45) || any;
    return any;
}

void testVoiceGate() {
    ryoku::VoiceGate hiss;
    check(!heardAny(hiss, -26, 75), "a steady hiss louder than -45 dB is not a voice");
    check(heardAny(hiss, -13, 5), "a voice 13 dB over that hiss is");
    check(!heardAny(hiss, -26, 75), "the hiss after the voice is silence again");

    ryoku::VoiceGate room;
    (void)heardAny(room, -65, 25);
    check(!heardAny(room, -30, 1), "one key click is not a voice");
    check(heardAny(room, -40, 4), "a quiet voice in a quiet room is");
    ryoku::VoiceGate muted;
    check(!heardAny(muted, -200, 50), "a muted microphone hears nothing");
}

// A hosted model gets the recording as a 16 kHz WAV, which must read back.
void testHostedSpeech() {
    const std::string path = "/tmp/ryoku-dictate-test/hosted.wav";
    const std::vector<float> pcm = {0.0f, 0.5f, -0.5f, 0.25f};
    std::string err;
    check(ryoku::writeWav16k(path, pcm, err), "a recording is written as WAV");
    std::vector<float> back;
    check(ryoku::readWav16k(path, back, err) && back.size() == 4 && std::fabs(back[1] - 0.5f) < 0.001f,
          "the WAV reads back the same samples");
    writeFile("/tmp/ryoku-dictate-test/ryoku/dictation.conf", "stt=groq\n");
    check(ryoku::Config::load().stt == "groq", "stt names a hosted model");
    writeFile("/tmp/ryoku-dictate-test/ryoku/dictation.conf", "stt=rm -rf\n");
    check(ryoku::Config::load().stt == "local", "an unknown stt stays on this computer");
}

void testSpoken() {
    const auto marks = ryoku::readSpoken(
        "Hello Kama How are you question mark new line I am fine period new paragraph see you at five exclamation mark.");
    check(marks.text == "Hello, How are you?\nI am fine.\n\nSee you at five!", "spoken marks become marks");
    check(ryoku::readSpoken("well hyphen known at sign home").text == "well-known@home", "a hyphen and @ join words");
    check(ryoku::readSpoken("He said quote hi quote.").text == "He said \"hi\"", "quotes open and close");
    const auto back = ryoku::readSpoken("Backspace three.");
    check(back.key == "BackSpace" && back.count == 3, "backspace three presses it three times");
    check(ryoku::readSpoken("Back space three.").key == "BackSpace", "back space in two words is the key");
    check(ryoku::readSpoken("Backspace too.").count == 2, "backspace too is backspace two");
    check(ryoku::readSpoken("New line I am fine, period.").text == "\nI am fine.", "the model's comma before a mark goes");
    const auto enter = ryoku::readSpoken("Enter.");
    check(enter.key == "Return" && enter.count == 1, "enter on its own is the key");
    check(ryoku::readSpoken("Scratch that.").scratch, "scratch that undoes the last words");
    const auto stop = ryoku::readSpoken("Stop dictation.");
    check(stop.text.empty() && stop.key.empty() && !stop.scratch, "stop dictation types nothing");
    check(ryoku::readSpoken("Press enter to continue.").text == "Press enter to continue.",
          "enter inside a sentence stays a word");
}

void testPartialDue() {
    check(!ryoku::partialDue(5000, 0, false), "no live text before speech");
    check(!ryoku::partialDue(500, 0, true), "not more often than every 800 ms");
    check(ryoku::partialDue(800, 0, true), "the first pass after speech starts");
    check(!ryoku::partialDue(900, 600, true), "never busier than half the time");
    check(ryoku::partialDue(1200, 600, true), "a 600 ms pass waits 1.2 s");
    check(!ryoku::partialDue(60000, 701, true), "a slow pass ends live text");
}

int main() {
    testConfig();
    testAutoStop();
    testVoiceGate();
    testHostedSpeech();
    testPartialDue();
    testSpoken();
    testUtf8();
    testTinyAsrJson();
    testPeelText();
    testKeymap();
    testSeatKeymap();
    testWav();
    std::printf("%s (%d failure%s)\n", failures == 0 ? "PASS" : "FAIL", failures,
                failures == 1 ? "" : "s");
    return failures == 0 ? 0 : 1;
}
