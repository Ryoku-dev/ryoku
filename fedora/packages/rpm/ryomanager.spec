%global debug_package %{nil}

Name:           ryomanager
Version:        0.6.1
Release:        1%{?dist}
Summary:        System manager for Ryoku
License:        GPL-3.0-only
URL:            https://github.com/Ryoku-dev/ryomanager
Source0:        ryomanager-%{version}.tar.gz
ExclusiveArch:  x86_64

BuildRequires:  desktop-file-utils
BuildRequires:  gcc-c++
BuildRequires:  golang >= 1.25
BuildRequires:  qt6-qtbase-devel
BuildRequires:  make
BuildRequires:  pkgconf-pkg-config
BuildRequires:  qt6-qtdeclarative-devel
Requires:       qt6-qtdeclarative
Requires:       hicolor-icon-theme
Requires:       qt6-qtsvg
Requires:       qt6-qtwayland
# Drive changes run through UDisks, which calls each file system's own tools.
Requires:       udisks2
Requires:       e2fsprogs
Requires:       btrfs-progs
Requires:       ntfs-3g
Requires:       ntfsprogs
Requires:       exfatprogs
Requires:       dosfstools
Requires:       xfsprogs
Requires:       f2fs-tools
Requires:       parted
Requires:       iproute
Requires:       nftables

%description
RyoManager shows system performance and manages processes, services, startup
apps, drives and network connections.

%prep
%autosetup

%build
GOFLAGS='-mod=vendor -modcacherw' make build

%install
make DESTDIR=%{buildroot} install
desktop-file-validate %{buildroot}%{_datadir}/applications/ryomanager.desktop

%files
%license LICENSE
%doc README.md
%{_bindir}/ryomanager
%{_bindir}/ryoku-manager
%{_datadir}/applications/ryomanager.desktop
%{_datadir}/icons/hicolor/512x512/apps/ryomanager.png
