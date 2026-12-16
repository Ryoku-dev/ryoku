%global debug_package %{nil}

Name:           ryotunes
Epoch:          1
Version:        2.12.0
Release:        1%{?dist}
Summary:        Native music app for the Ryoku desktop
License:        GPL-3.0-or-later AND GPL-3.0-only AND Apache-2.0 AND BSD-2-Clause AND BSD-3-Clause AND CC0-1.0 AND ISC AND MIT AND OFL-1.1 AND Unlicense
URL:            https://github.com/Ryoku-dev/ryotunes
Source0:        ryotunes-%{version}.tar.gz
# fetch/ryotunes.sh writes false for a stable release, true for a prerelease.
Source1:        ryotunes-prerelease
ExclusiveArch:  x86_64

BuildRequires:  gcc
BuildRequires:  golang >= 1.26
BuildRequires:  pkgconf-pkg-config
BuildRequires:  wayland-devel
BuildRequires:  libxkbcommon-devel
BuildRequires:  libxkbcommon-x11-devel
BuildRequires:  libX11-devel
BuildRequires:  libXcursor-devel
BuildRequires:  libXfixes-devel
BuildRequires:  libglvnd-devel
BuildRequires:  vulkan-headers
BuildRequires:  mpv-devel
BuildRequires:  libogg-devel
BuildRequires:  libvorbis-devel
BuildRequires:  flac-devel
BuildRequires:  mpg123-devel
BuildRequires:  alsa-lib-devel
BuildRequires:  desktop-file-utils
BuildRequires:  systemd-rpm-macros
Requires:       mpv
Requires:       yt-dlp
Requires:       /usr/bin/ffmpeg
Requires:       desktop-file-utils
Requires:       hicolor-icon-theme
Requires:       xdg-utils
Requires:       polkit
Requires:       vulkan-loader
Requires:       mesa-dri-drivers
Suggests:       cava
Suggests:       pipewire-utils

%description
Ryotunes includes a native music player, background playback daemon,
command-line client and sync server.

%prep
%autosetup

%build
mkdir -p build
export GOTOOLCHAIN=local GOPROXY=off
flags="-s -w -X github.com/ryoku-dev/ryotunes/internal/version.Version=%{version}"
flags="$flags -X github.com/ryoku-dev/ryotunes/internal/version.prerelease=$(cat %{SOURCE1})"
CGO_ENABLED=1 go build -mod=vendor -trimpath -buildmode=pie -ldflags="$flags" \
    -o build/ ./cmd/ryotunes ./cmd/ryotunesd
CGO_ENABLED=0 go build -mod=vendor -trimpath -buildmode=pie -ldflags="$flags" \
    -o build/ ./cmd/ryotunes-cli ./cmd/ryotunes-sync

%install
for exe in ryotunes ryotunesd ryotunes-cli ryotunes-sync; do
    install -Dm0755 build/$exe %{buildroot}%{_bindir}/$exe
done
install -Dm0755 release/diagnostics.sh %{buildroot}%{_bindir}/ryotunes-diagnostics
install -Dm0644 release/linux/ryotunesd.socket %{buildroot}%{_userunitdir}/ryotunesd.socket
install -Dm0644 release/linux/ryotunesd.service %{buildroot}%{_userunitdir}/ryotunesd.service
install -Dm0644 release/linux/90-ryotunes.preset %{buildroot}%{_userpresetdir}/90-ryotunes.preset
install -Dm0644 release/linux/ryotunes.desktop %{buildroot}%{_datadir}/applications/ryotunes.desktop
install -Dm0644 release/linux/dev.ryoku.ryotunes.metainfo.xml \
    %{buildroot}%{_metainfodir}/dev.ryoku.ryotunes.metainfo.xml
install -Dm0644 release/matugen/ryotunes.json %{buildroot}%{_datadir}/ryotunes/matugen/ryotunes.json
for size in 32 64 128 256 512; do
    install -Dm0644 assets/icons/${size}x${size}.png \
        %{buildroot}%{_datadir}/icons/hicolor/${size}x${size}/apps/ryotunes.png
done
install -Dm0644 assets/icons/ryotunes.svg %{buildroot}%{_datadir}/icons/hicolor/scalable/apps/ryotunes.svg
desktop-file-validate %{buildroot}%{_datadir}/applications/ryotunes.desktop

%post
%systemd_user_post ryotunesd.socket

%preun
%systemd_user_preun ryotunesd.socket

%postun
%systemd_user_postun_with_restart ryotunesd.service

%files
%license LICENSE NOTICE THIRD_PARTY_NOTICES
%doc README.md UPSTREAM.md
%{_bindir}/ryotunes
%{_bindir}/ryotunesd
%{_bindir}/ryotunes-cli
%{_bindir}/ryotunes-sync
%{_bindir}/ryotunes-diagnostics
%{_userunitdir}/ryotunesd.socket
%{_userunitdir}/ryotunesd.service
%{_userpresetdir}/90-ryotunes.preset
%{_datadir}/ryotunes/
%{_datadir}/applications/ryotunes.desktop
%{_metainfodir}/dev.ryoku.ryotunes.metainfo.xml
%{_datadir}/icons/hicolor/*/apps/ryotunes.png
%{_datadir}/icons/hicolor/scalable/apps/ryotunes.svg
