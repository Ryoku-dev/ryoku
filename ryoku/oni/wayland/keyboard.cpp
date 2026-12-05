#include "insert.hpp"

#include <iostream>
#include <string>
#include <vector>

int main(int argc, char **argv) {
    if (argc < 2 || (std::string(argv[1]) == "type" && argc != 2)
        || (std::string(argv[1]) == "key" && (argc < 3 || argc > 7))
        || (std::string(argv[1]) != "type" && std::string(argv[1]) != "key")) {
        std::cerr << "usage: ryoku-oni-keyboard type | key <keysym> [modifiers...]\n";
        return 2;
    }
    std::string text;
    if (std::string(argv[1]) == "type") {
        char buffer[4097];
        std::cin.read(buffer, sizeof(buffer));
        text.assign(buffer, static_cast<size_t>(std::cin.gcount()));
        if (text.empty() || text.size() > 4096 || text.find('\0') != std::string::npos) {
            std::cerr << "invalid text length\n";
            return 2;
        }
    }
    ryoku::Inserter input;
    std::string error;
    if (!input.connect(error)) {
        std::cerr << error << '\n';
        return 1;
    }
    const bool ok = std::string(argv[1]) == "type"
        ? input.typeFast(text, error)
        : input.key(argv[2], std::vector<std::string>(argv + 3, argv + argc), error);
    if (!ok) {
        std::cerr << error << '\n';
        return 1;
    }
    return 0;
}
