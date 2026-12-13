# DNF reads the build dependencies before Qt is installed.
%global qt_build %(pkg-config --modversion Qt6Core 2>/dev/null || echo 0)
Name:           hyprland-qt-support
Version:        0.1.0
Release:        15.qt%{qt_build}%{?dist}
Summary:        Qt Quick style for Hyprland applications
License:        BSD-3-Clause
URL:            https://github.com/hyprwm/hyprland-qt-support
Source0:        %{url}/archive/v%{version}.tar.gz#/%{name}-%{version}.tar.gz
%global debug_package %{nil}

BuildRequires:  cmake
BuildRequires:  gcc-c++
BuildRequires:  hyprlang-devel
BuildRequires:  pkgconf-pkg-config
BuildRequires:  qt6-qtbase-devel
BuildRequires:  qt6-qtdeclarative-devel

%description
The Hyprland authentication agent uses this Qt Quick style. Building it
alongside Quickshell keeps both on the distribution's Qt private API.

%prep
%autosetup

%build
test "%{qt_build}" != 0
%cmake -DCMAKE_INSTALL_LIBDIR=%{_libdir} -DINSTALL_QMLDIR=%{_libdir}/qt6/qml
%cmake_build

%install
%cmake_install

%files
%license LICENSE
%doc README.md
%{_libdir}/libhyprland-quick-style-impl.so
%{_libdir}/libhyprland-quick-style.so
%{_libdir}/qt6/qml/org/hyprland/
