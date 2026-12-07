Name:           ryoku-shell
Version:        0.1
Epoch:          1
Release:        1%{?dist}
Summary:        ryoku-shell desktop component
License:        GPL-3.0-or-later AND MIT AND BSD-3-Clause AND BSD-2-Clause AND Apache-2.0 AND OFL-1.1 AND Zlib
URL:            https://ryoku.dev
Source0:        ryoku-%{version}.tar.gz
%global debug_package %{nil}
BuildRequires:  bash
BuildRequires:  coreutils
BuildRequires:  findutils
BuildRequires:  golang >= 1.26.4
BuildRequires:  gcc
BuildRequires:  gcc-c++
BuildRequires:  pkgconf-pkg-config
BuildRequires:  wayland-devel
BuildRequires:  wayland-protocols-devel
BuildRequires:  libxkbcommon-devel
BuildRequires:  libxkbcommon-x11-devel
BuildRequires:  libX11-devel
BuildRequires:  libxcb-devel
BuildRequires:  libXcursor-devel
BuildRequires:  libXfixes-devel
BuildRequires:  mesa-libEGL-devel
BuildRequires:  vulkan-headers
BuildRequires:  ffmpeg-free-devel
Requires:       quickshell >= 0.3.0
Requires:       /usr/bin/ffmpeg
Requires:       libwayland-client
Requires:       libwayland-cursor
Requires:       libwayland-egl
Requires:       libwayland-server
Requires:       libX11
Requires:       libxcb
Requires:       libXcursor
Requires:       libXfixes
Requires:       libglvnd
Requires:       libglvnd-egl
Requires:       vulkan-loader
Requires:       libxkbcommon
Requires:       jq
Requires:       python3
Requires:       python3-gobject
Requires:       at-spi2-core
Requires:       grim
Requires:       uv
Requires:       socat
Requires:       gum
Requires:       qrencode
Requires:       upower
Requires:       brightnessctl
Requires:       ddcutil
Requires:       wtype
Requires:       wl-clipboard
Requires:       zenity
Requires:       ppd-service
Requires:       NetworkManager
Requires:       NetworkManager-wifi
Requires:       curl
Requires:       libnotify
Requires:       inotify-tools
Requires:       easyeffects
Requires:       lsp-plugins-lv2
Requires:       lv2-calf-plugins
Requires:       yt-dlp
Requires:       bubblewrap
Requires:       libsecret
Requires:       prowl-bin
Requires:       obscura-bin
Requires:       agent-browser-bin
Requires:       claude-agent-acp-bin
Requires:       codex-acp-bin
Requires:       piper-tts-bin
Requires:       piper-voice-en-us-ljspeech
Suggests:       kde-connect
Suggests:       git
Suggests:       qt6-qtimageformats

%description
ryoku-shell, built from the shared Ryoku source and package payload recipe.

%prep
%setup -q -n ryoku-%{version}

%build
export RYOKU_PKGVER=%{version}
bash fedora/packages/rpm/stage-package.sh %{name} "$PWD/stage" %{_libdir}

%install
cp -a stage/. %{buildroot}/
find %{buildroot} -type f -o -type l | sed 's|^%{buildroot}||' > rpm-files

%preun
# $1 is 0 only on removal, never on upgrade.
if [ "$1" -eq 0 ] && [ -x /usr/lib/ryoku/oni-retire-users ]; then
  /usr/lib/ryoku/oni-retire-users || :
fi

%files -f rpm-files
