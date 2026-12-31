Name:           ryoku-dictation
Version:        1.0.0
Release:        1%{?dist}
Summary:        Ryoku voice typing: local Parakeet, Whisper, TinyASR and Peel Listen speech-to-text
License:        GPL-3.0-or-later AND Apache-2.0 AND MIT
URL:            https://ryoku.dev
Source0:        ryoku-%{version}.tar.gz
%global debug_package %{nil}
BuildRequires:  bash
BuildRequires:  cmake
BuildRequires:  ninja-build
BuildRequires:  gcc-c++
BuildRequires:  cargo
BuildRequires:  git-core
BuildRequires:  pkgconf-pkg-config
BuildRequires:  pipewire-devel
BuildRequires:  wayland-devel
BuildRequires:  libxkbcommon-devel
BuildRequires:  vulkan-loader-devel
BuildRequires:  vulkan-headers
BuildRequires:  spirv-headers-devel
BuildRequires:  glslc
Requires:       glibc
Requires:       libgcc
Requires:       libstdc++
Requires:       pipewire
Requires:       libwayland-client
Requires:       libwayland-cursor
Requires:       libwayland-egl
Requires:       libwayland-server
Requires:       libxkbcommon
Requires:       wl-clipboard
Requires:       vulkan-loader
Requires:       libwayland-cursor
Requires:       libwayland-egl
Requires:       libwayland-server

%description
Ryoku's own voice typing engine: a small daemon that records through PipeWire,
transcribes locally with transcribe.cpp or TinyASR, and can download Peel
Listen 1 with its sherpa-onnx CPU runtime when selected in Settings.
Speech models are downloaded separately in Settings.

%prep
%setup -q -n ryoku-%{version}

%build
export RYOKU_SRC="$PWD"
export RYOKU_BUILD_DIR="$PWD/.ryoku-build"
mkdir -p "$RYOKU_BUILD_DIR"
bash release/packages/ryoku-dictation/payload.sh build

%install
export RYOKU_SRC="$PWD"
export RYOKU_BUILD_DIR="$PWD/.ryoku-build"
bash release/packages/ryoku-dictation/payload.sh install %{buildroot} systemd

%files
%license %{_licensedir}/ryoku-dictation/NOTICE.md
%license %{_licensedir}/ryoku-dictation/LICENSE.sherpa-onnx
%license %{_licensedir}/ryoku-dictation/LICENSE.ONNXRUNTIME-MIT
%doc %{_docdir}/ryoku-dictation/README.md
%{_bindir}/ryoku-dictate
%{_userunitdir}/ryoku-dictate.service
/usr/lib/ryoku/dictation/
