#include "tinyasr_json.hpp"

#include <cstdint>

namespace ryoku {
namespace {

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
            if (cp >= 0xd800 && cp <= 0xdbff) {
                if (at + 6 > json.size() || json[at] != '\\' || json[at + 1] != 'u')
                    return false;
                at += 2;
                uint32_t low = 0;
                for (int i = 0; i < 4; ++i) {
                    const int digit = hexDigit(json[at++]);
                    if (digit < 0) return false;
                    low = (low << 4) | static_cast<uint32_t>(digit);
                }
                if (low < 0xdc00 || low > 0xdfff) return false;
                cp = 0x10000 + ((cp - 0xd800) << 10) + (low - 0xdc00);
            } else if (cp >= 0xdc00 && cp <= 0xdfff) {
                return false;
            }
            appendUtf8(out, cp);
            break;
        }
        default: return false;
        }
    }
    return false;
}

} // namespace

bool appendTinyAsrWords(std::string_view json, std::string& text) {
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

} // namespace ryoku
