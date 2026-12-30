Name:           ryogami
Version:        0.1
Epoch:          1
Release:        1%{?dist}
Summary:        ryogami desktop component
License:        GPL-3.0-or-later
URL:            https://ryoku.dev
Source0:        ryoku-%{version}.tar.gz
%global debug_package %{nil}
BuildRequires:  bash
BuildRequires:  coreutils
BuildRequires:  cmake
BuildRequires:  ninja-build
BuildRequires:  findutils
BuildRequires:  golang >= 1.26.4
BuildRequires:  gcc
BuildRequires:  pkgconf-pkg-config
BuildRequires:  gtk3-devel
BuildRequires:  gtk-layer-shell-devel
BuildRequires:  webkit2gtk4.1-devel
BuildRequires:  qt6-qtbase-devel
BuildRequires:  qt6-qtbase-private-devel
BuildRequires:  qt6-qtdeclarative-devel
BuildRequires:  qt6-qtshadertools-devel
BuildRequires:  qt6-qtmultimedia-devel
BuildRequires:  vulkan-headers
BuildRequires:  wayland-devel
BuildRequires:  wayland-protocols-devel
BuildRequires:  ffmpeg-free-devel
BuildRequires:  libva-devel
Requires:       quickshell >= 0.3.0
Requires:       /usr/bin/ffmpeg
Requires:       libva
# Fedora's ffmpeg-free can otherwise resolve libopenh264 to its no-codec stub.
Requires:       openh264
Requires:       ImageMagick
Requires:       qt6-qtmultimedia
Requires:       qt6-qtimageformats
Requires:       skwd-paper-bin
Requires:       gtk3
Requires:       gtk-layer-shell
Requires:       webkit2gtk4.1
Requires:       pulseaudio-libs
Requires:       pulseaudio-utils
Suggests:       yt-dlp

%description
ryogami, built from the shared Ryoku source and package payload recipe.

%prep
%setup -q -n ryoku-%{version}

%build
export RYOKU_PKGVER=%{version}
bash fedora/packages/rpm/stage-package.sh %{name} "$PWD/stage" %{_libdir}

%install
cp -a stage/. %{buildroot}/
find %{buildroot} -type f -o -type l | sed 's|^%{buildroot}||' > rpm-files

%files -f rpm-files
