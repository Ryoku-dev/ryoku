Name:           ryoku-hub
Version:        0.1
Epoch:          1
Release:        1%{?dist}
Summary:        ryoku-hub desktop component
License:        GPL-3.0-or-later
URL:            https://ryoku.dev
Source0:        ryoku-%{version}.tar.gz
%global debug_package %{nil}
BuildRequires:  bash
BuildRequires:  coreutils
BuildRequires:  findutils
BuildRequires:  golang >= 1.26.4
BuildRequires:  gcc-c++
BuildRequires:  pkgconf-pkg-config
BuildRequires:  wayland-devel
BuildRequires:  libxkbcommon-devel
BuildRequires:  pipewire-devel
BuildRequires:  libdrm-devel
BuildRequires:  ffmpeg-free-devel
Requires:       libwayland-client
Requires:       libwayland-cursor
Requires:       libwayland-egl
Requires:       libwayland-server
Requires:       libxkbcommon
Requires:       libgcc
Requires:       libstdc++
Requires:       bubblewrap
Requires:       libwebp-tools
Requires:       /usr/bin/ffmpeg
Requires:       /usr/bin/ffprobe
Requires:       openh264
Requires:       pipewire
Requires:       libsecret
Suggests:       python3
Suggests:       git
Suggests:       cmake
Suggests:       gcc
Suggests:       gcc-c++
Suggests:       make

%description
ryoku-hub, built from the shared Ryoku source and package payload recipe.

%prep
%setup -q -n ryoku-%{version}

%build
export RYOKU_PKGVER=%{version}
bash fedora/packages/rpm/stage-package.sh %{name} "$PWD/stage" %{_libdir}

%install
cp -a stage/. %{buildroot}/
find %{buildroot} -type f -o -type l | sed 's|^%{buildroot}||' > rpm-files

%files -f rpm-files
