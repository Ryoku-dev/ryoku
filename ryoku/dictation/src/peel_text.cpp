#include "peel_text.hpp"

#include <cctype>
#include <string>

namespace ryoku {
namespace {

size_t lastWordStart(const std::string& text) {
    const size_t space = text.find_last_of(' ');
    return space == std::string::npos ? 0 : space + 1;
}

void uppercaseFirstLowercase(std::string& text) {
    for (auto at = lastWordStart(text); at < text.size(); ++at) {
        char& c = text[at];
        const auto byte = static_cast<unsigned char>(c);
        if (std::islower(byte)) {
            c = static_cast<char>(std::toupper(byte));
            return;
        }
    }
}

void uppercaseLastWord(std::string& text) {
    for (auto at = lastWordStart(text); at < text.size(); ++at)
        text[at] = static_cast<char>(std::toupper(static_cast<unsigned char>(text[at])));
}

void appendWord(std::string& text, std::string_view word) {
    if (word.empty())
        return;
    if (!text.empty())
        text.push_back(' ');
    text.append(word);
}

void applyMarker(std::string& out, std::string_view marker) {
    if (marker == "<cap>") {
        if (!out.empty())
            uppercaseFirstLowercase(out);
    } else if (marker == "<upp>") {
        if (!out.empty())
            uppercaseLastWord(out);
    } else if (marker == "<.>" || marker == "<,>" || marker == "<?>" ||
               marker == "<!>") {
        if (!out.empty())
            out.push_back(marker[1]);
    }
}

} // namespace

std::string tidyPeelText(std::string_view text) {
    constexpr std::string_view markers[] = {"<cap>", "<upp>", "<unk>", "<.>", "<,>", "<?>", "<!>"};
    std::string out;
    size_t at = 0;
    while (at < text.size()) {
        if (std::isspace(static_cast<unsigned char>(text[at]))) {
            ++at;
            continue;
        }

        size_t next = text.size();
        std::string_view marker;
        for (const auto candidate : markers) {
            const size_t found = text.find(candidate, at);
            if (found < next) {
                next = found;
                marker = candidate;
            }
        }
        const size_t space = text.find_first_of(" \t\r\n", at);
        if (space < next) {
            appendWord(out, text.substr(at, space - at));
            at = space;
            continue;
        }
        if (next > at)
            appendWord(out, text.substr(at, next - at));
        if (next == text.size())
            break;
        if (marker != "<unk>")
            applyMarker(out, marker);
        at = next + marker.size();
    }
    return out;
}

} // namespace ryoku
