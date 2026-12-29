#include "engine.hpp"
#include "config.hpp"

#include <transcribe.h>
#include <tinyasr.h>
#include <tinylid.h>

#include <algorithm>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <filesystem>
#include <fstream>
#include <iterator>
#include <string>
#include <string_view>
#include <vector>

#include <unistd.h>

namespace ryoku {
namespace {

std::vector<uint8_t> readBytes(const std::string& path) {
    std::ifstream input(path, std::ios::binary);
    if (!input)
        return {};
    return std::vector<uint8_t>(std::istreambuf_iterator<char>(input), {});
}

void appendUtf8(std::string& out, uint32_t codepoint) {
    if (codepoint <= 0x7f) {
        out.push_back(static_cast<char>(codepoint));
    } else if (codepoint <= 0x7ff) {
        out.push_back(static_cast<char>(0xc0 | (codepoint >> 6)));
        out.push_back(static_cast<char>(0x80 | (codepoint & 0x3f)));
    } else if (codepoint <= 0xffff) {
        out.push_back(static_cast<char>(0xe0 | (codepoint >> 12)));
        out.push_back(static_cast<char>(0x80 | ((codepoint >> 6) & 0x3f)));
        out.push_back(static_cast<char>(0x80 | (codepoint & 0x3f)));
    } else {
        out.push_back(static_cast<char>(0xf0 | (codepoint >> 18)));
        out.push_back(static_cast<char>(0x80 | ((codepoint >> 12) & 0x3f)));
        out.push_back(static_cast<char>(0x80 | ((codepoint >> 6) & 0x3f)));
        out.push_back(static_cast<char>(0x80 | (codepoint & 0x3f)));
    }
}

int hexDigit(char c) {
    if (c >= '0' && c <= '9') return c - '0';
    if (c >= 'a' && c <= 'f') return c - 'a' + 10;
    if (c >= 'A' && c <= 'F') return c - 'A' + 10;
    return -1;
}

bool readJsonString(std::string_view json, size_t& at, std::string& out) {
    if (at >= json.size() || json[at++] != '"')
        return false;
    while (at < json.size()) {
        const char c = json[at++];
        if (c == '"')
            return true;
        if (c != '\\') {
            out.push_back(c);
            continue;
        }
        if (at >= json.size()) return false;
        const char escaped = json[at++];
        switch (escaped) {
        case '"': out.push_back('"'); break;
        case '\\': out.push_back('\\'); break;
        case '/': out.push_back('/'); break;
        case 'b': out.push_back('\b'); break;
        case 'f': out.push_back('\f'); break;
        case 'n': out.push_back('\n'); break;
        case 'r': out.push_back('\r'); break;
        case 't': out.push_back('\t'); break;
        case 'u': {
            if (at + 4 > json.size()) return false;
            uint32_t cp = 0;
            for (int i = 0; i < 4; ++i) {
                const int digit = hexDigit(json[at++]);
                if (digit < 0) return false;
                cp = (cp << 4) | static_cast<uint32_t>(digit);
            }
            if (cp >= 0xd800 && cp <= 0xdbff && at + 6 <= json.size()
                && json[at] == '\\' && json[at + 1] == 'u') {
                at += 2;
                uint32_t low = 0;
                for (int i = 0; i < 4; ++i) {
                    const int digit = hexDigit(json[at++]);
                    if (digit < 0) return false;
                    low = (low << 4) | static_cast<uint32_t>(digit);
                }
                if (low < 0xdc00 || low > 0xdfff) return false;
                cp = 0x10000 + ((cp - 0xd800) << 10) + (low - 0xdc00);
            }
            appendUtf8(out, cp);
            break;
        }
        default: return false;
        }
    }
    return false;
}

bool appendTinyWords(std::string_view json, std::string& text) {
    size_t at = 0;
    while ((at = json.find("\"text\":", at)) != std::string_view::npos) {
        at += 7;
        std::string word;
        if (!readJsonString(json, at, word))
            return false;
        const size_t objectEnd = json.find('}', at);
        const size_t joinKey = json.find("\"join\":true", at);
        const bool join = joinKey != std::string_view::npos
            && (objectEnd == std::string_view::npos || joinKey < objectEnd);
        if (!text.empty() && !join && text.back() != '\n' && !word.empty() && word.front() != '\n')
            text.push_back(' ');
        text += word;
    }
    const auto first = text.find_first_not_of(" \t\n\r");
    if (first == std::string::npos) {
        text.clear();
    } else {
        text.erase(0, first);
        while (!text.empty() && (text.back() == ' ' || text.back() == '\t'))
            text.pop_back();
    }
    return true;
}

// The library polls this between decode steps. Kept out of the class so no
// library type leaks into the header.
struct AbortHook {
    static bool check(void* user) {
        auto* engine = static_cast<Engine*>(user);
        return engine && engine->stopRequested();
    }
};

// The engine library and its ggml backend modules live in one directory, and
// that directory is where the optional GPU module appears when a user installs
// the backend package. Candidates are tried in order so the same binary works
// from an install, from a build tree and from a package staging root without
// anyone setting an environment variable: the configured override, the layout
// next to the executable, the system directory, then the library's own guess.
std::vector<std::string> backendCandidates() {
    std::vector<std::string> out;
    if (const char* configured = std::getenv("RYOKU_DICTATION_BACKENDS")) {
        if (*configured)
            out.emplace_back(configured);
    }

    char exe[4096];
    const ssize_t length = readlink("/proc/self/exe", exe, sizeof(exe) - 1);
    if (length > 0) {
        exe[length] = '\0';
        std::filesystem::path dir = std::filesystem::path(exe).parent_path();
        out.push_back((dir.parent_path() / "lib" / "ryoku" / "dictation").string());
        out.push_back((dir / "bin").string());
    }

    if (const char* prefix = std::getenv("RYOKU_DICTATION_PREFIX")) {
        if (*prefix)
            out.push_back(std::string(prefix) + "/usr/lib/ryoku/dictation");
    }
    out.emplace_back("/usr/lib/ryoku/dictation");
    return out;
}

void ensureBackends() {
    static bool done = [] {
        // A directory only counts if it actually holds backend modules: probing
        // an empty one makes the library log a warning about a path that was
        // never meant to be a backend directory.
        const auto hasModules = [](const std::string& dir) {
            std::error_code ec;
            if (!std::filesystem::is_directory(dir, ec))
                return false;
            for (const auto& entry : std::filesystem::directory_iterator(dir, ec)) {
                if (entry.path().filename().string().rfind("libggml", 0) == 0)
                    return true;
            }
            return false;
        };

        // The daemon reports what it can do through its socket; the library's
        // own chatter has no place in a desktop session's stderr.
        transcribe_log_set(nullptr, nullptr);
        for (const auto& dir : backendCandidates()) {
            if (!hasModules(dir))
                continue;
            if (transcribe_init_backends(dir.c_str()) == TRANSCRIBE_OK
                && transcribe_device_count() > 0)
                return true;
        }
        transcribe_init_backends_default();
        return true;
    }();
    (void)done;
}

transcribe_backend_request pickBackend(const std::string& device, std::string& err) {
    ensureBackends();
    if (device == "cpu")
        return TRANSCRIBE_BACKEND_CPU;
    if (device != "gpu")
        return TRANSCRIBE_BACKEND_AUTO;

    for (const auto backend : {TRANSCRIBE_BACKEND_VULKAN, TRANSCRIBE_BACKEND_CUDA,
                               TRANSCRIBE_BACKEND_ROCM}) {
        if (transcribe_backend_available(backend))
            return backend;
    }
    err = "GPU support is unavailable; check the engine installation and Vulkan driver";
    return TRANSCRIBE_BACKEND_AUTO;
}

} // namespace

Engine::~Engine() { unload(); }

void Engine::unload() {
    if (session) {
        transcribe_session_free(session);
        session = nullptr;
    }
    if (tinyLid) {
        tinylid_free(tinyLid);
        tinyLid = nullptr;
    }
    if (tinyModel) {
        tinyasr_free(tinyModel);
        tinyModel = nullptr;
    }
    abortRequested = false;
    abortedFlag = false;
}

bool Engine::load(const std::string& path, const std::string& device, int threads,
                  std::string& err) {
    unload();
    ensureBackends();
    if (path.empty()) {
        err = "no speech model installed";
        return false;
    }

    if (std::filesystem::path(path).extension() == ".tzf") {
        if (device == "gpu") {
            err = "TinyASR currently runs on the CPU";
            return false;
        }
        const std::string dir = Config::userModelDir();
        const std::string vad = dir + "/silero_vad.onnx";
        const std::string lid = dir + "/tinylid.bin";
        char message[512] = {};
        tinyModel = tinyasr_load_file(path.c_str(), vad.c_str(), message, sizeof message);
        if (!tinyModel) {
            err = std::string("cannot load TinyASR model: ") + message;
            return false;
        }
        const auto lidBytes = readBytes(lid);
        tinyLid = tinylid_load(lidBytes.data(), lidBytes.size());
        const auto vadBytes = readBytes(vad);
        if (!tinyLid || vadBytes.empty() || tinylid_set_vad(tinyLid, vadBytes.data(), vadBytes.size()) != 0) {
            unload();
            err = "TinyASR language detection files are missing or invalid; reinstall the model";
            return false;
        }
        tinyasr_set_threads(tinyModel, static_cast<uint32_t>(std::max(1, threads)));
        tinylid_set_threads(tinyLid, static_cast<uint32_t>(std::max(1, threads)));
        return true;
    }

    transcribe_init_backends_default();

    auto backend = pickBackend(device, err);
    if (!err.empty())
        return false;

    transcribe_model_load_params loadParams;
    transcribe_model_load_params_init(&loadParams);
    loadParams.backend = backend;

    transcribe_session_params sessionParams;
    transcribe_session_params_init(&sessionParams);
    sessionParams.n_threads = threads;

    const auto status = transcribe_open(path.c_str(), &loadParams, &sessionParams, &session);
    if (status != TRANSCRIBE_OK) {
        session = nullptr;
        err = std::string("cannot load model: ") + transcribe_status_string(status);
        return false;
    }
    transcribe_set_abort_callback(session, &AbortHook::check, this);

    // Build the compute graphs once, here, against a half second of silence.
    // A GPU backend compiles its shaders on the first real run, which cost 11 s
    // of "Preparing" on a cold box; paying it while the card already says
    // Preparing is the honest place to put it.
    warmUp();
    return true;
}

void Engine::warmUp() {
    static constexpr int samples = 8000; // 0.5 s at 16 kHz
    std::vector<float> silence(samples, 0.0f);
    transcribe_run_params params;
    transcribe_run_params_init(&params);
    params.timestamps = TRANSCRIBE_TIMESTAMPS_NONE;
    // A warm-up that fails is not a load failure: the next real run reports the
    // engine's own error, which is the one the user needs to see.
    (void)transcribe_run(session, silence.data(), samples, &params);
}

std::string Engine::backend() const {
    if (tinyModel)
        return "CPU";
    if (!session)
        return "";
    const char* name = transcribe_model_backend(transcribe_get_model(session));
    return name ? name : "";
}

bool Engine::run(const std::vector<float>& pcm, const std::string& language, std::string& text,
                 std::string& err) {
    text.clear();
    if (tinyModel) {
        if (pcm.empty()) {
            err = "nothing was recorded";
            return false;
        }
        if (stopRequested()) {
            err = "cancelled";
            return false;
        }
        std::string selected = language;
        if (selected.empty()) {
            std::string candidates;
            for (uint32_t i = 0; i < tinyasr_lang_count(tinyModel); ++i) {
                const char* code = tinyasr_lang(tinyModel, i);
                if (!code) continue;
                if (!candidates.empty()) candidates.push_back(',');
                candidates += code;
            }
            char detected[32] = {};
            if (tinylid_detect(tinyLid, pcm.data(), pcm.size(), candidates.c_str(), detected,
                               sizeof detected, nullptr) != 1) {
                err = "TinyASR could not detect a supported spoken language";
                return false;
            }
            selected = detected;
        }
        char message[512] = {};
        tinyasr_file* file = tinyasr_file_new(tinyModel, selected.c_str(), 0, message, sizeof message);
        if (!file) {
            err = std::string("cannot start TinyASR: ") + message;
            return false;
        }
        tinyasr_file_push(file, pcm.data(), pcm.size());
        tinyasr_file_finish(file);
        const char* piece = nullptr;
        while ((piece = tinyasr_file_next(file)) != nullptr) {
            if (!appendTinyWords(piece, text)) {
                tinyasr_file_free(file);
                text.clear();
                err = "TinyASR returned invalid text";
                return false;
            }
        }
        tinyasr_file_free(file);
        if (stopRequested()) {
            text.clear();
            err = "cancelled";
            return false;
        }
        return true;
    }
    if (!session) {
        err = "engine is not loaded";
        return false;
    }
    if (pcm.empty()) {
        err = "nothing was recorded";
        return false;
    }

    abortRequested = false;
    abortedFlag = false;

    transcribe_run_params params;
    transcribe_run_params_init(&params);
    params.task = TRANSCRIBE_TASK_TRANSCRIBE;
    params.timestamps = TRANSCRIBE_TIMESTAMPS_NONE;
    if (!language.empty())
        params.language = language.c_str();

    const auto status =
        transcribe_run(session, pcm.data(), static_cast<int>(pcm.size()), &params);
    abortedFlag = abortRequested.load();
    if (status != TRANSCRIBE_OK) {
        err = std::string(abortedFlag ? "cancelled: " : "transcription failed: ")
            + transcribe_status_string(status);
        return false;
    }
    const char* full = transcribe_full_text(session);
    text = full ? full : "";
    return true;
}

void Engine::abort() { abortRequested = true; }

bool gpuAvailable(std::string& which) {
    ensureBackends();
    for (const auto backend : {TRANSCRIBE_BACKEND_VULKAN, TRANSCRIBE_BACKEND_CUDA,
                               TRANSCRIBE_BACKEND_ROCM}) {
        if (!transcribe_backend_available(backend))
            continue;
        which = backend == TRANSCRIBE_BACKEND_VULKAN ? "vulkan"
            : backend == TRANSCRIBE_BACKEND_CUDA   ? "cuda"
                                                   : "rocm";
        return true;
    }
    which.clear();
    return false;
}

std::string availableBackends() {
    std::string list = "cpu";
    std::string which;
    if (gpuAvailable(which))
        list += "," + which;
    return list;
}

} // namespace ryoku
