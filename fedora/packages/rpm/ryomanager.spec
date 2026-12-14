%global debug_package %{nil}

Name:           ryomanager
Version:        0.5.0
Release:        1%{?dist}
Summary:        System manager for Ryoku
License:        GPL-3.0-only
URL:            https://github.com/Ryoku-dev/ryomanager
Source0:        ryomanager-%{version}.tar.gz
ExclusiveArch:  x86_64

BuildRequires:  desktop-file-utils
BuildRequires:  gcc
BuildRequires:  golang >= 1.25
BuildRequires:  gtk3-devel
BuildRequires:  make
BuildRequires:  pkgconf-pkg-config
BuildRequires:  webkit2gtk4.1-devel
Requires:       gtk3
Requires:       hicolor-icon-theme
Requires:       webkit2gtk4.1
Suggests:       udisks2
Suggests:       ntfs-3g
Suggests:       exfatprogs
Suggests:       dosfstools
Suggests:       iproute
Suggests:       nftables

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
