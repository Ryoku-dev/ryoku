Name:           prowl-engine
Version:        0.19.3
Release:        1%{?dist}
Summary:        Local code search and navigation for developers and coding agents
License:        MIT
URL:            https://github.com/neur0map/prowl-engine
Source0:        %{url}/releases/download/v%{version}/prowl-linux-amd64#/prowl-%{version}
Source1:        %{url}/raw/v%{version}/LICENSE#/prowl-%{version}-LICENSE
Source2:        %{url}/raw/v%{version}/NOTICE.md#/prowl-%{version}-NOTICE.md
ExclusiveArch:  x86_64
AutoReqProv:    no
%global debug_package %{nil}

Provides:       prowl = %{version}-%{release}
Obsoletes:      prowl < %{version}-%{release}
Obsoletes:      prowl-bin < %{version}-%{release}

%description
Prowl answers questions about a code base from a local index: where something
is, what it does and what depends on it, each cited to file and line. It works
offline. Ryoni carries its own copy, so this package is for using Prowl on its
own.

%prep
cp -p %{SOURCE1} LICENSE
cp -p %{SOURCE2} NOTICE.md

%build

%install
install -Dpm0755 %{SOURCE0} %{buildroot}%{_bindir}/prowl

%files
%license LICENSE NOTICE.md
%{_bindir}/prowl
