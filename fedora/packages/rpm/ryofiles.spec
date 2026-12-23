%global debug_package %{nil}

Name:           ryofiles
Version:        0.13.0.r89
Release:        2%{?dist}
Summary:        Experimental file manager in your Ryoku style
# upstream has not chosen a licence yet
License:        LicenseRef-Not-Stated
URL:            https://github.com/Ryoku-dev/ryofiles
Source0:        %{url}/releases/download/v%{version}/ryofiles-%{version}.tar.gz
ExclusiveArch:  x86_64

BuildRequires:  bash
BuildRequires:  desktop-file-utils
BuildRequires:  golang >= 1.25
Requires:       ryoku-desktop
Requires:       quickshell
Requires:       bubblewrap
Requires:       /usr/bin/ffmpeg
Requires:       /usr/bin/bsdtar
Requires:       /usr/bin/bsdcat
Requires:       glib2
Requires:       hicolor-icon-theme
Requires:       poppler-utils
Requires:       shared-mime-info
Requires:       util-linux
Recommends:     git-core

%description
Ryofiles browses files and places in the style and colours of the Ryoku
desktop. It opens pictures and documents for previews inside a sandbox. It is
experimental and has not had a security review, so keep backups.

%prep
%autosetup

%build

%install
GOPROXY=off GOFLAGS=-buildmode=pie RYOFILES_LDFLAGS='-s -w' ./package.sh --destdir %{buildroot} --prefix /usr
desktop-file-validate %{buildroot}%{_datadir}/applications/ryofiles.desktop

%files
%doc README.md
%{_bindir}/ryofiles
%{_bindir}/ryoku-ryofiles-lock
%{_datadir}/ryofiles/
%{_datadir}/applications/ryofiles.desktop
%{_datadir}/icons/hicolor/256x256/apps/ryofiles.png
