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
# The provider speaks 0.1.0's JSON-lines msg dialect, which the newer typed
# action request replaces, so a build below the validated one is refused. A bump
# has to re-run ryoku-dev-verify-umbriel-config against the new build.
Requires:       umbriel >= 0.1.0.r1737.a5acdbc
Requires:       xdg-desktop-portal-umbriel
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
