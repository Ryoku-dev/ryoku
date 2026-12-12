Name:           ryoku-desktop-umbriel
Version:        0.1
Epoch:          1
Release:        1%{?dist}
Summary:        ryoku-desktop-umbriel desktop component
License:        GPL-3.0-or-later
URL:            https://ryoku.dev
Source0:        ryoku-%{version}.tar.gz
%global debug_package %{nil}
BuildRequires:  bash
BuildRequires:  coreutils
BuildRequires:  findutils
BuildRequires:  golang >= 1.26.4
Requires:       ryoku-desktop = %{epoch}:%{version}-%{release}
# The compositor comes from Terra's nightly repository (enabled by the
# installer and by `ryoku wm use`), not from Ryoku; the nightly pair tracks
# upstream main, so a dialect change lands there before it lands anywhere
# else. Ryoku ships the provider and desktop around it.
Requires:       umbriel-nightly
Requires:       xdg-desktop-portal-umbriel-nightly
# Terra's nightlies declare no Conflicts of their own, so without these the
# Ryoku-built packages they replace would file-conflict (both ship the same
# binaries) instead of being removed by the same transaction.
Conflicts:      umbriel
Conflicts:      xdg-desktop-portal-umbriel
Requires:       xorg-x11-server-Xwayland
# night-light backend: ryoku-wm-umbriel caps claims nightLight and reports
# wlsunset as its process.
Requires:       wlsunset
Provides:       ryoku-desktop-compositor

%description
ryoku-desktop-umbriel, built from the shared Ryoku source and package payload recipe.

%prep
%setup -q -n ryoku-%{version}

%build
export RYOKU_PKGVER=%{version}
bash fedora/packages/rpm/stage-package.sh %{name} "$PWD/stage" %{_libdir}

%install
cp -a stage/. %{buildroot}/
find %{buildroot} -type f -o -type l | sed 's|^%{buildroot}||' > rpm-files

%files -f rpm-files
