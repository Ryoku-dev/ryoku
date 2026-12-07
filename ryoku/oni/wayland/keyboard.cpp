#include "insert.hpp"

#include <cstdio>
#include <iostream>
#include <string>
#include <vector>

namespace {

constexpr size_t bareLimit = 4096;
constexpr size_t streamLimit = 65536;

// Reads at most two bytes past the limit, so an oversized input is refused
// without being read whole, and a limit-sized text with its final newline fits.
bool readText(size_t limit, bool dropFinalNewline, std::string& text) {
    std::vector<char> buffer(limit + 2);
    size_t total = 0;
    while (total < buffer.size()) {
        const size_t n = std::fread(buffer.data() + total, 1, buffer.size() - total, stdin);
        if (n == 0) {
            break;
        }
        total += n;
    }
    if (std::ferror(stdin)) {
        return false;
    }
    text.assign(buffer.data(), total);
    if (dropFinalNewline && !text.empty() && text.back() == '\n') {
        text.pop_back();
    }
    return !text.empty() && text.size() <= limit && text.find('\0') == std::string::npos;
}

} // namespace

int main(int argc, char **argv) {
    const std::string verb = argc >= 2 ? argv[1] : "";
    const bool typeBare = verb == "type" && argc == 2;
    const bool typeStream = verb == "type" && argc == 3 && std::string(argv[2]) == "-";
    const bool keyPress = verb == "key" && argc >= 3 && argc <= 7;
    if (!typeBare && !typeStream && !keyPress) {
        std::cerr << "usage: onid-keyboard type [-] | key <keysym> [modifiers...]\n";
        return 2;
    }
    std::string text;
    if ((typeBare && !readText(bareLimit, false, text)) || (typeStream && !readText(streamLimit, true, text))) {
        std::cerr << "invalid text length\n";
        return 2;
    }
    ryoku::Inserter input;
    std::string error;
    if (!input.connect(error)) {
        std::cerr << error << '\n';
        return 1;
    }
    const bool ok = keyPress
        ? input.key(argv[2], std::vector<std::string>(argv + 3, argv + argc), error)
        : input.typeFast(text, error);
    if (!ok) {
        std::cerr << error << '\n';
        return 1;
    }
    return 0;
}
