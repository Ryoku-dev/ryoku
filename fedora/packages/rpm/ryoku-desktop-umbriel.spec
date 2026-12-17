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
# The compositor and its portal come from Terra (enabled by the installer and
# by `ryoku wm use`), not from Ryoku. Terra's stable pair and its nightly pair
# conflict with each other; the Obsoletes move a box that took the nightly to
# the stable pair in an ordinary upgrade, with no --allowerasing. The nightly
# completions require umbriel-nightly by version, so they go too.
Requires:       umbriel
Requires:       xdg-desktop-portal-umbriel
Obsoletes:      umbriel-nightly
Obsoletes:      xdg-desktop-portal-umbriel-nightly
Obsoletes:      umbriel-nightly-bash-completion
Obsoletes:      umbriel-nightly-zsh-completion
Obsoletes:      umbriel-nightly-fish-completion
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
