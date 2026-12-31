# ryoku-dictate: Ryoku's own voice typing engine.
#
# Capture is PipeWire, insertion is the Wayland virtual-keyboard protocol, and
# speech engines are transcribe.cpp (MIT, ggml), TinyASR (Apache-2.0), and
# sherpa-onnx (Apache-2.0), all pinned at a revision. The engines are fetched
# at build time, never vendored into the tree: an upgrade is one version and
# one hash.
#
# The binary ships prebuilt in ryoku-dictation, so the installed machine needs
# no toolchain, no Python, and no second process for the meter.
cmake_minimum_required(VERSION 3.20)
if(POLICY CMP0135)
    cmake_policy(SET CMP0135 NEW)
endif()
if(POLICY CMP0169)
    cmake_policy(SET CMP0169 OLD)
endif()
project(ryoku-dictate LANGUAGES C CXX)

set(CMAKE_CXX_STANDARD 20)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_POSITION_INDEPENDENT_CODE ON)
# The payload copies the engine and backend modules into one private directory.
# Each library needs its own lookup path for transitive dependencies.
set(CMAKE_INSTALL_RPATH "$ORIGIN")
set(CMAKE_BUILD_RPATH_USE_ORIGIN ON)
if(NOT CMAKE_BUILD_TYPE)
    set(CMAKE_BUILD_TYPE Release)
endif()

option(RYOKU_DICTATION_GPU "Build the Vulkan ggml backend" ON)
option(RYOKU_DICTATION_TEST "Build the unit tests" ON)

find_package(PkgConfig REQUIRED)
pkg_check_modules(PIPEWIRE REQUIRED IMPORTED_TARGET libpipewire-0.3)
pkg_check_modules(WAYLAND REQUIRED IMPORTED_TARGET wayland-client)
pkg_check_modules(XKB REQUIRED IMPORTED_TARGET xkbcommon)
find_package(Threads REQUIRED)
find_program(CARGO_EXECUTABLE cargo REQUIRED)
include(FetchContent)

# ── the speech engine, pinned ────────────────────────────────────────────────
set(TRANSCRIBE_VERSION 0.6.0)
set(TRANSCRIBE_SHA256 ae169b69f2406878d61401c2779f7ba33e7de9328b6703362add4aabfcb28253)

set(TRANSCRIBE_BUILD_TESTS OFF CACHE BOOL "" FORCE)
set(TRANSCRIBE_BUILD_EXAMPLES OFF CACHE BOOL "" FORCE)
set(TRANSCRIBE_BUILD_TOOLS OFF CACHE BOOL "" FORCE)
set(TRANSCRIBE_USE_SYSTEM_BLAS OFF CACHE BOOL "" FORCE)
set(TRANSCRIBE_VULKAN ${RYOKU_DICTATION_GPU} CACHE BOOL "" FORCE)
# The engine and its ggml backends are always shared modules in one directory,
# and the backends are always loadable: that is what makes the CPU/GPU switch a
# setting rather than a second package. The base package ships the CPU module;
# the optional GPU package drops libggml-vulkan.so into the same directory and
# the daemon finds it at startup.
set(TRANSCRIBE_BUILD_SHARED ON CACHE BOOL "" FORCE)
set(TRANSCRIBE_GGML_BACKEND_DL ON CACHE BOOL "" FORCE)
# Upstream's install rules would put ggml's headers, CMake configs and its own
# /usr/lib/libggml.so into a desktop runtime package -- and on a box that already
# carries a ggml build, that collides with it. ggml's install rules are not
# switchable, so the payload copies exactly the files we ship and the rpath is
# written at link time instead.
set(TRANSCRIBE_INSTALL OFF CACHE BOOL "" FORCE)

if(TRANSCRIBE_SRC)
    set(TRANSCRIBE_ROOT "${TRANSCRIBE_SRC}")
    add_subdirectory("${TRANSCRIBE_SRC}" "${CMAKE_BINARY_DIR}/transcribe" EXCLUDE_FROM_ALL)
else()
    # Date the unpacked files now, not by the archive: a build folder kept from
    # the last version would otherwise count the new sources as already built.
    if(POLICY CMP0135)
        cmake_policy(SET CMP0135 NEW)
    endif()
    include(FetchContent)
    FetchContent_Declare(transcribe
        URL "https://github.com/handy-computer/transcribe.cpp/archive/refs/tags/v${TRANSCRIBE_VERSION}.tar.gz"
        URL_HASH "SHA256=${TRANSCRIBE_SHA256}")
    FetchContent_MakeAvailable(transcribe)
    set(TRANSCRIBE_ROOT "${transcribe_SOURCE_DIR}")
endif()
# Upstream publishes its public headers as ${CMAKE_SOURCE_DIR}/include, which is
# this project's root when it is embedded. Name the real directory.
target_include_directories(transcribe PUBLIC "${TRANSCRIBE_ROOT}/include")

# TinyASR's small Rust library exposes a stable C API. Link it statically so
# dictation remains a single process; users download speech packs from Settings.
set(TINYASR_REVISION c2e03f26442ab2e4b9e14c3919a85eede2f86d84)
if(TINYASR_SRC)
    set(TINYASR_ROOT "${TINYASR_SRC}")
else()
    # The repository carries every speech pack, so its archive is over 1 GB for
    # under 1 MB of code. Fetch the code alone; the commit id pins the bytes.
    set(TINYASR_ROOT "${CMAKE_CURRENT_BINARY_DIR}/tinyasr-src")
    if(NOT EXISTS "${TINYASR_ROOT}/.git/fetched-${TINYASR_REVISION}")
        find_package(Git REQUIRED)
        file(REMOVE_RECURSE "${TINYASR_ROOT}")
        set(tinyasr_git "${GIT_EXECUTABLE}" -C "${TINYASR_ROOT}")
        execute_process(COMMAND "${GIT_EXECUTABLE}" init -q "${TINYASR_ROOT}" COMMAND_ERROR_IS_FATAL ANY)
        execute_process(COMMAND ${tinyasr_git} remote add origin https://github.com/dkaraush/tinyasr
            COMMAND_ERROR_IS_FATAL ANY)
        execute_process(COMMAND ${tinyasr_git} sparse-checkout set --no-cone /Cargo.toml /LICENSE /include /src
            COMMAND_ERROR_IS_FATAL ANY)
        execute_process(COMMAND ${tinyasr_git} fetch -q --depth 1 --filter=blob:none origin ${TINYASR_REVISION}
            COMMAND_ERROR_IS_FATAL ANY)
        execute_process(COMMAND ${tinyasr_git} checkout -q FETCH_HEAD COMMAND_ERROR_IS_FATAL ANY)
        file(TOUCH "${TINYASR_ROOT}/.git/fetched-${TINYASR_REVISION}")
    endif()
endif()
set(TINYASR_TARGET_DIR "${CMAKE_CURRENT_BINARY_DIR}/tinyasr-target")
set(TINYASR_LIBRARY "${TINYASR_TARGET_DIR}/release/libtinyasr.a")
add_custom_command(OUTPUT "${TINYASR_LIBRARY}"
    COMMAND "${CARGO_EXECUTABLE}" build --release --features c-api
        --manifest-path "${TINYASR_ROOT}/Cargo.toml" --target-dir "${TINYASR_TARGET_DIR}"
    DEPENDS "${TINYASR_ROOT}/Cargo.toml" "${TINYASR_ROOT}/src/lib.rs"
    WORKING_DIRECTORY "${TINYASR_ROOT}"
    VERBATIM)
add_custom_target(tinyasr-build DEPENDS "${TINYASR_LIBRARY}")
add_library(tinyasr STATIC IMPORTED GLOBAL)
set_target_properties(tinyasr PROPERTIES IMPORTED_LOCATION "${TINYASR_LIBRARY}")
add_dependencies(tinyasr tinyasr-build)

# Peel Listen 1 uses sherpa-onnx's C API for its Zipformer transducer. Compile
# against pinned headers; the model and CPU runtime are downloaded from
# Settings together, only when the user selects Peel Listen 1.
set(SHERPA_ONNX_VERSION 2.0.4)
set(SHERPA_ONNX_SOURCE_SHA256 f3688e5c97c6f2bf8cfd2bcfb4740005373a281054663162c52b026eebca2de1)
if(SHERPA_ONNX_SRC)
    set(SHERPA_ONNX_ROOT "${SHERPA_ONNX_SRC}")
else()
    FetchContent_Declare(sherpa_onnx_headers
        URL "https://github.com/k2-fsa/sherpa-onnx/archive/refs/tags/v${SHERPA_ONNX_VERSION}.tar.gz"
        URL_HASH "SHA256=${SHERPA_ONNX_SOURCE_SHA256}")
    FetchContent_GetProperties(sherpa_onnx_headers)
    if(NOT sherpa_onnx_headers_POPULATED)
        FetchContent_Populate(sherpa_onnx_headers)
    endif()
    set(SHERPA_ONNX_ROOT "${sherpa_onnx_headers_SOURCE_DIR}")
endif()

foreach(required IN ITEMS "${SHERPA_ONNX_ROOT}/sherpa-onnx/c-api/c-api.h"
                          "${SHERPA_ONNX_ROOT}/LICENSE")
    if(NOT EXISTS "${required}")
        message(FATAL_ERROR "Peel Listen build input is incomplete: ${required}")
    endif()
endforeach()
# ── the Wayland protocol we implement ───────────────────────────────────────
find_program(WAYLAND_SCANNER wayland-scanner REQUIRED)
set(VK_XML "${CMAKE_CURRENT_SOURCE_DIR}/proto/virtual-keyboard-unstable-v1.xml")
set(VK_HEADER "${CMAKE_CURRENT_BINARY_DIR}/virtual-keyboard-unstable-v1-client-protocol.h")
set(VK_SOURCE "${CMAKE_CURRENT_BINARY_DIR}/virtual-keyboard-unstable-v1-protocol.c")
add_custom_command(OUTPUT "${VK_HEADER}"
    COMMAND "${WAYLAND_SCANNER}" client-header "${VK_XML}" "${VK_HEADER}"
    DEPENDS "${VK_XML}" VERBATIM)
add_custom_command(OUTPUT "${VK_SOURCE}"
    COMMAND "${WAYLAND_SCANNER}" private-code "${VK_XML}" "${VK_SOURCE}"
    DEPENDS "${VK_XML}" VERBATIM)

add_executable(ryoku-dictate
    src/main.cpp
    src/config.cpp
    src/engine.cpp
    src/peel_text.cpp
    src/tinyasr_json.cpp
    src/capture.cpp
    src/insert.cpp
    src/wav.cpp
    "${VK_SOURCE}"
    "${VK_HEADER}")
target_include_directories(ryoku-dictate PRIVATE
    src
    "${CMAKE_CURRENT_BINARY_DIR}"
    "${SHERPA_ONNX_ROOT}"
    "${TINYASR_ROOT}/include")
target_link_libraries(ryoku-dictate PRIVATE
    transcribe
    tinyasr
    PkgConfig::PIPEWIRE
    PkgConfig::WAYLAND
    PkgConfig::XKB
    Threads::Threads
    ${CMAKE_DL_LIBS}
    m
    rt)

add_custom_command(TARGET ryoku-dictate POST_BUILD
    COMMAND "${CMAKE_COMMAND}" -E make_directory "${CMAKE_CURRENT_BINARY_DIR}/ryoku-dictation-licenses"
    COMMAND "${CMAKE_COMMAND}" -E copy_if_different
        "${SHERPA_ONNX_ROOT}/LICENSE"
        "${CMAKE_CURRENT_BINARY_DIR}/ryoku-dictation-licenses/LICENSE.sherpa-onnx"
    VERBATIM)


set_target_properties(ryoku-dictate PROPERTIES
    INSTALL_RPATH "$ORIGIN/../lib/ryoku/dictation")

if(RYOKU_DICTATION_TEST)
    enable_testing()
    add_executable(dictate-test
        tests/main.cpp
        src/peel_text.cpp
        src/tinyasr_json.cpp
        src/config.cpp
        src/wav.cpp
        src/insert.cpp
        "${VK_SOURCE}"
        "${VK_HEADER}")
    target_include_directories(dictate-test PRIVATE src "${CMAKE_CURRENT_BINARY_DIR}")
    # insert.cpp needs the protocol, config and wav are pure; no engine, no pw.
    target_link_libraries(dictate-test PRIVATE
        PkgConfig::WAYLAND PkgConfig::XKB Threads::Threads)
    add_test(NAME dictate-unit COMMAND dictate-test)
    if(CMAKE_BUILD_WITH_INSTALL_RPATH AND CMAKE_READELF)
        # The payload copies the linked files directly. A trailing colon
        # would also make the loader search the current working directory.
        foreach(lib IN ITEMS transcribe ggml ggml-base ggml-cpu ggml-vulkan)
            if(TARGET ${lib})
                add_test(NAME runpath-${lib} COMMAND "${CMAKE_READELF}" -d "$<TARGET_FILE:${lib}>")
                set_tests_properties(runpath-${lib} PROPERTIES
                    PASS_REGULAR_EXPRESSION [=[\[\$ORIGIN\]]=])
            endif()
        endforeach()
    endif()
endif()
