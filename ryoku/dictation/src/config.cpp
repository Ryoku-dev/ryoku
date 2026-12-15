#include "config.hpp"

#include <algorithm>
#include <cmath>
#include <cctype>
#include <cstdlib>
#include <filesystem>
#include <fstream>
#include <string>
#include <unistd.h>
#include <utility>
#include <vector>

namespace ryoku {
namespace {

std::string env(const char* key, const std::string& fallback) {
    const char* value = std::getenv(key);
    return value && *value ? std::string(value) : fallback;
}

std::string trim(const std::string& text) {
    const auto first = text.find_first_not_of(" \t\r\n");
    if (first == std::string::npos)
        return {};
    const auto last = text.find_last_not_of(" \t\r\n");
    return text.substr(first, last - first + 1);
}

int bounded(const std::string& text, int low, int high, int fallback) {
    char* end = nullptr;
    const long value = std::strtol(text.c_str(), &end, 10);
    if (end == text.c_str() || value < low || value > high)
        return fallback;
    return static_cast<int>(value);
}

bool truthy(const std::string& text) {
    return text == "true" || text == "1" || text == "yes" || text == "on";
}

} // namespace

const char* Config::sourceKey() { return "source"; }

std::string Config::path() {
    return env("XDG_CONFIG_HOME", env("HOME", ".") + "/.config") + "/ryoku/dictation.conf";
}

std::string Config::systemModel() {
    return env("RYOKU_DICTATION_PREFIX", "")
        + "/usr/share/ryoku/dictation/models/parakeet-tdt_ctc-110m-Q8_0.gguf";
}

std::string Config::userModelDir() {
    return env("XDG_DATA_HOME", env("HOME", ".") + "/.local/share") + "/ryoku/dictation/models";
}

std::string Config::socketPath() {
    const std::string runtime = env("XDG_RUNTIME_DIR", "");
    if (!runtime.empty())
        return runtime + "/ryoku-dictate.sock";
    return "/tmp/ryoku-dictate-" + std::to_string(::getuid()) + ".sock";
}

Config Config::load() {
    Config config;
    std::ifstream file(path());
    std::string line;
    while (std::getline(file, line)) {
        const auto equals = line.find('=');
        if (equals == std::string::npos || line[0] == '#')
            continue;
        const std::string key = trim(line.substr(0, equals));
        const std::string value = trim(line.substr(equals + 1));
        if (key == "enabled")
            config.enabled = truthy(value);
        else if (key == "stt" && (value == "local" || value == "openai" || value == "groq" || value == "xai" || value == "elevenlabs"))
            config.stt = value;
        else if (key == "model")
            config.model = value;
        else if (key == "device" && (value == "auto" || value == "cpu" || value == "gpu"))
            config.device = value;
        else if (key == "source")
            config.source = value == "default" ? std::string() : value;
        else if (key == "language" && value == "auto")
            config.language.clear();
        else if (key == "language")
            config.language = value;
        else if (key == "mode" && (value == "paste" || value == "type"))
            config.mode = value;
        else if (key == "max_duration_secs")
            config.maxDurationSecs = bounded(value, 10, 1800, config.maxDurationSecs);
        else if (key == "silence_ms")
            config.silenceMs = bounded(value, 0, 10000, config.silenceMs);
        else if (key == "silence_db")
            config.silenceDb = bounded(value, -80, -10, config.silenceDb);
        else if (key == "type_delay_ms")
            config.typeDelayMs = bounded(value, 0, 100, config.typeDelayMs);
        else if (key == "idle_unload_secs")
            config.idleUnloadSecs = bounded(value, 0, 3600, config.idleUnloadSecs);
        else if (key == "spoken_punctuation")
            config.spokenPunctuation = truthy(value);
    }
    return config;
}

std::string Config::resolveModel(const Config& config) {
    if (!config.model.empty())
        return std::filesystem::exists(config.model) ? config.model : std::string();

    const std::string system = systemModel();
    const std::string name = std::filesystem::path(system).filename().string();
    const std::string user = userModelDir() + "/" + name;
    if (std::filesystem::exists(user))
        return user;
    if (std::filesystem::exists(system))
        return system;

    std::string newest;
    std::filesystem::file_time_type newestAt{};
    std::error_code ec;
    for (const auto& entry : std::filesystem::directory_iterator(userModelDir(), ec)) {
        if (!entry.is_regular_file() || entry.path().extension() != ".gguf")
            continue;
        const auto at = entry.last_write_time(ec);
        if (newest.empty() || at > newestAt) {
            newest = entry.path().string();
            newestAt = at;
        }
    }
    return newest;
}

namespace {

// a word as said, without the case or the marks the model put around it
std::string bare(const std::string& word) {
    std::string out;
    for (char c : word)
        if (std::isalnum(static_cast<unsigned char>(c)) || c == '\'' || (c & 0x80))
            out += static_cast<char>(std::tolower(static_cast<unsigned char>(c)));
    return out;
}

// "kama", "coma" and "commer" are how Parakeet hears "comma"
const std::vector<std::pair<std::string, std::string>> spokenMarks = {
    {"new paragraph", "\n\n"}, {"new line", "\n"}, {"new sentence", "."}, {"question mark", "?"},
    {"exclamation mark", "!"}, {"exclamation point", "!"}, {"full stop", "."}, {"semi colon", ";"},
    {"at sign", "@"}, {"hash tag", "#"}, {"percent sign", "%"}, {"comma", ","}, {"kama", ","},
    {"coma", ","}, {"commer", ","}, {"period", "."}, {"colon", ":"}, {"semicolon", ";"}, {"apostrophe", "'"},
    {"quote", "\""}, {"dash", "-"}, {"hyphen", "-"}, {"hashtag", "#"}, {"percent", "%"},
    {"asterisk", "*"},
};

int spokenCount(const std::string& word) {
    // as the model spells two and four said alone
    if (word == "to" || word == "too")
        return 2;
    if (word == "for")
        return 4;
    static const std::vector<std::string> words = {"one", "two", "three", "four", "five",
                                                   "six", "seven", "eight", "nine", "ten"};
    for (size_t i = 0; i < words.size(); ++i)
        if (word == words[i])
            return static_cast<int>(i) + 1;
    const int n = std::atoi(word.c_str());
    return n > 0 ? std::min(n, 50) : 0;
}

} // namespace

Spoken readSpoken(const std::string& said) {
    std::vector<std::string> words;
    std::string bareText;
    for (size_t at = 0; at < said.size();) {
        const auto start = said.find_first_not_of(" \n\t", at);
        if (start == std::string::npos)
            break;
        const auto end = std::min(said.find_first_of(" \n\t", start), said.size());
        words.push_back(said.substr(start, end - start));
        const auto b = bare(words.back());
        if (!b.empty())
            bareText += (bareText.empty() ? "" : " ") + b;
        at = end;
    }

    // the model writes the key as "back space" as often as not
    if (bareText.rfind("back space", 0) == 0)
        bareText.erase(4, 1);
    Spoken out;
    if (bareText == "scratch that") {
        out.scratch = true;
        return out;
    }
    if (bareText == "stop dictation" || bareText == "stop notes")
        return out;
    const auto space = bareText.find(' ');
    const std::string first = bareText.substr(0, space);
    const int count = space == std::string::npos ? 1 : spokenCount(bareText.substr(space + 1));
    for (const auto& [spoken, key] : std::vector<std::pair<std::string, std::string>>{
             {"backspace", "BackSpace"}, {"enter", "Return"}, {"tab", "Tab"}, {"escape", "Escape"}}) {
        if (first == spoken && count > 0) {
            out.key = key;
            out.count = count;
            return out;
        }
    }

    // marks join the word before them; a new line or paragraph takes the
    // space away on both sides; the word after a sentence's end is capital
    bool capital = false;
    bool glue = false;
    bool quoted = false;
    for (size_t i = 0; i < words.size(); ++i) {
        std::string mark;
        size_t used = 0;
        for (const auto& [spoken, symbol] : spokenMarks) {
            const auto n = static_cast<size_t>(std::count(spoken.begin(), spoken.end(), ' ') + 1);
            std::string joined;
            for (size_t j = i; j < i + n && j < words.size(); ++j)
                joined += (joined.empty() ? "" : " ") + bare(words[j]);
            if (i + n <= words.size() && joined == spoken) {
                mark = symbol;
                used = n;
                break;
            }
        }
        if (used == 0) {
            std::string word = words[i];
            if (capital && !word.empty())
                word[0] = static_cast<char>(std::toupper(static_cast<unsigned char>(word[0])));
            if (!out.text.empty() && !glue)
                out.text += ' ';
            out.text += word;
            capital = glue = false;
            continue;
        }
        // the model's own mark on a spoken one ("mark.") is dropped with it,
        // and so is its comma before one ("fine, period")
        while (!out.text.empty() && out.text.back() == ' ')
            out.text.pop_back();
        if (std::string(",.?!:;").find(mark) != std::string::npos)
            while (!out.text.empty() && std::string(",;:").find(out.text.back()) != std::string::npos)
                out.text.pop_back();
        // a quote opens before a word and closes after one
        if ((mark == "\"" && !quoted) || mark == "*")
            out.text += out.text.empty() ? "" : " ";
        out.text += mark;
        glue = mark == "\n" || mark == "\n\n" || mark == "-" || mark == "'" || mark == "@" || mark == "#"
            || (mark == "\"" && !quoted);
        if (mark == "\"")
            quoted = !quoted;
        capital = mark == "." || mark == "?" || mark == "!" || mark == "\n" || mark == "\n\n";
        i += used - 1;
    }
    return out;
}

bool VoiceGate::hear(float rms, int tickMs, int minDb) {
    floor = std::min(rms, floor * std::pow(10.0f, 0.05f * float(tickMs) / 1000.0f));
    const float over = std::max(floor * 2.5f, std::pow(10.0f, float(minDb) / 20.0f));
    loudMs = rms > over ? loudMs + tickMs : 0;
    return loudMs >= 120;
}

bool partialDue(long long sinceLastMs, long long lastCostMs, bool hadSpeech) {
    return hadSpeech && lastCostMs <= 700 && sinceLastMs >= std::max(800LL, 2 * lastCostMs);
}

AutoStop autoStop(const Config& config, long long elapsedMs, long long silentMs, bool hadSpeech,
                  int noSpeechMs) {
    if (config.maxDurationSecs > 0 && elapsedMs >= config.maxDurationSecs * 1000LL)
        return AutoStop::MaxDuration;
    if (!hadSpeech)
        return noSpeechMs > 0 && elapsedMs >= noSpeechMs ? AutoStop::NoSpeech : AutoStop::None;
    return config.silenceMs > 0 && silentMs >= config.silenceMs ? AutoStop::Silence : AutoStop::None;
}

} // namespace ryoku
