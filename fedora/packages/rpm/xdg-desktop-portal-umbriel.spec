%global commit 12a0bdca2d3bfdd0ba837d6e4aaed8d9840ec93a
%global shortcommit 12a0bdc

Name:           xdg-desktop-portal-umbriel
Version:        0.1.0.r101.%{shortcommit}
Release:        1%{?dist}
Summary:        xdg-desktop-portal backend for the Umbriel compositor
License:        MIT
URL:            https://github.com/noctalia-dev/xdg-desktop-portal-umbriel
Source0:        %{url}/archive/%{commit}.tar.gz#/xdg-desktop-portal-umbriel-%{version}.tar.gz
%global debug_package %{nil}

BuildRequires:  bash
BuildRequires:  meson
BuildRequires:  ninja-build
BuildRequires:  gcc-c++
BuildRequires:  cmake
BuildRequires:  pkgconf-pkg-config
BuildRequires:  systemd-rpm-macros
BuildRequires:  sdbus-cpp-devel
BuildRequires:  pipewire-devel
BuildRequires:  wayland-devel
BuildRequires:  wayland-protocols-devel
BuildRequires:  libdrm-devel
BuildRequires:  mesa-libgbm-devel
BuildRequires:  cairo-devel
BuildRequires:  tomlplusplus-devel
BuildRequires:  json-devel
BuildRequires:  stb_image_resize2-devel
BuildRequires:  libglvnd-devel
BuildRequires:  freetype-devel
BuildRequires:  fontconfig-devel
BuildRequires:  pango-devel
BuildRequires:  harfbuzz-devel
BuildRequires:  libxkbcommon-devel
BuildRequires:  glib2-devel
Requires:       cairo
Requires:       fontconfig
Requires:       freetype
Requires:       libgcc
Requires:       libstdc++
Requires:       glib2
Requires:       glibc
Requires:       harfbuzz
Requires:       libdrm
Requires:       libglvnd
Requires:       pipewire-libs
Requires:       libxkbcommon
Requires:       mesa-dri-drivers
Requires:       mesa-libGL
Requires:       pango
Requires:       sdbus-cpp
Requires:       tomlplusplus
Requires:       libwayland-client
Requires:       libwayland-cursor
Requires:       libwayland-egl
Requires:       libwayland-server
Requires:       xdg-desktop-portal

%description
The xdg-desktop-portal backend for the Umbriel compositor: screencast,
screenshot, input capture, and global shortcuts, plus the share picker it
activates. Fedora's default libexecdir keeps the D-Bus unit's Exec and the
compiled-in picker path in the same directory.

%prep
%autosetup -n xdg-desktop-portal-umbriel-%{commit}

%build
%meson -Dtests=false
%meson_build

%install
%meson_install

%files
%license LICENSE
%{_libexecdir}/umbriel-share-picker
%{_libexecdir}/xdg-desktop-portal-umbriel
%{_datadir}/dbus-1/services/org.freedesktop.impl.portal.desktop.umbriel.service
%{_datadir}/xdg-desktop-portal-umbriel/
%{_datadir}/xdg-desktop-portal/portals/umbriel.portal
%{_datadir}/xdg-desktop-portal/umbriel-portals.conf
%{_userunitdir}/xdg-desktop-portal-umbriel.service
