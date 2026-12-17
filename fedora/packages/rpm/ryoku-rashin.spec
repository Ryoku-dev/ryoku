Name:           ryoku-rashin
Version:        0.1
Epoch:          1
Release:        1%{?dist}
Summary:        Transitional package: Rashin no longer ships with Ryoku
License:        GPL-3.0-or-later
URL:            https://ryoku.dev
Source0:        ryoku-%{version}.tar.gz
BuildArch:      noarch

%description
Carries a v1 box over to v2. v1's Rashin required ryoku-desktop at its exact
version, and v1's updater syncs only the installed packages the repository
still serves, so without a newer ryoku-rashin dnf refuses the v2 upgrade. This
one requires nothing; ryoku doctor then removes it.

%prep
%setup -q -n ryoku-%{version}

%files
