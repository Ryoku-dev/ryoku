%global commit a5acdbc91027b209d11acdf87d8b7a9d3f09fe46
%global shortcommit a5acdbc

Name:           umbriel
Version:        0.1.0.r1737.%{shortcommit}
Release:        1%{?dist}
Summary:        A Wayland compositor built on wlroots
License:        MIT
URL:            https://github.com/noctalia-dev/umbriel
Source0:        %{url}/archive/%{commit}.tar.gz#/umbriel-%{version}.tar.gz
%global debug_package %{nil}

BuildRequires:  bash
BuildRequires:  meson
BuildRequires:  ninja-build
BuildRequires:  gcc-c++
BuildRequires:  cmake
BuildRequires:  pkgconf-pkg-config
BuildRequires:  systemd-rpm-macros
BuildRequires:  systemd-devel
BuildRequires:  wlroots-devel
BuildRequires:  wayland-devel
BuildRequires:  wayland-protocols-devel
BuildRequires:  libxkbcommon-devel
BuildRequires:  libinput-devel
BuildRequires:  libei-devel
BuildRequires:  pixman-devel
BuildRequires:  tomlplusplus-devel
BuildRequires:  json-devel
BuildRequires:  cairo-devel
BuildRequires:  pango-devel
BuildRequires:  libdrm-devel
BuildRequires:  libdisplay-info-devel
BuildRequires:  lcms2-devel
BuildRequires:  libxcb-devel
BuildRequires:  xcb-util-wm-devel
BuildRequires:  mesa-libgbm-devel
BuildRequires:  libglvnd-devel
BuildRequires:  jemalloc-devel
Requires:       cairo
Requires:       libgcc
Requires:       libstdc++
Requires:       glibc
Requires:       jemalloc
Requires:       lcms2
Requires:       libdisplay-info
Requires:       libdrm
Requires:       libei
Requires:       libglvnd
Requires:       libinput
Requires:       libxcb
Requires:       libxkbcommon
Requires:       mesa-dri-drivers
Requires:       mesa-libGL
Requires:       pango
Requires:       pixman
Requires:       systemd-libs
Requires:       tomlplusplus
Requires:       libwayland-client
Requires:       libwayland-cursor
Requires:       libwayland-egl
Requires:       libwayland-server
Requires:       xcb-util-wm
Requires:       wlroots
Requires:       xdg-desktop-portal-umbriel
Requires:       xorg-x11-server-Xwayland

%description
Umbriel is a Wayland compositor built on wlroots. Ryoku builds the pinned
upstream commit so the ryoku-desktop-umbriel edition resolves its compositor
from Ryoku's own repository. The tests and the harness-only IPC stay compiled
out of a release build.

%prep
%autosetup -n umbriel-%{commit}
# A release tarball carries no .git, so upstream's vcs_tag() would compile
# 'unknown' into the binary. Stamp the pinned commit so --version names it.
sed -i 's/@VCS_TAG@/%{shortcommit}/' src/core/git_revision.h.in

%build
%meson -Dtests=disabled -Dharness=disabled --libexecdir=%{_lib}
%meson_build

%install
%meson_install

%files
%license LICENSE
%{_bindir}/start-umbriel
%{_bindir}/umbriel
%{_datadir}/umbriel/
%{_datadir}/wayland-sessions/umbriel.desktop
%{_prefix}/lib/dinit.d/user/umbriel
%{_prefix}/lib/dinit.d/user/umbriel-session
%{_userunitdir}/umbriel-session.target
%{_userunitdir}/umbriel-shutdown.target
%{_userunitdir}/umbriel.service
