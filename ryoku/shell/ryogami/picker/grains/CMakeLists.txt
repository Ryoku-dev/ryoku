# Kept separate from the picker so the desktop can load Sand on demand
# without instantiating picker singletons or pulling in its QML dependencies.
set(grains_output "${CMAKE_BINARY_DIR}/qml/Ryoku/Ryogami/Grains")
qt_add_qml_module(ryogami-grains
    URI Ryoku.Ryogami.Grains
    VERSION 1.0
    OUTPUT_DIRECTORY "${grains_output}"
    SOURCES sandgrains.cpp sandgrains.h
)
target_link_libraries(ryogami-grains PRIVATE Qt6::Quick)
set_target_properties(ryogami-grains ryogami-grainsplugin PROPERTIES
    LIBRARY_OUTPUT_DIRECTORY "${grains_output}")
set_target_properties(ryogami-grainsplugin PROPERTIES
    INSTALL_RPATH "$ORIGIN"
    BUILD_WITH_INSTALL_RPATH ON)
qt_add_shaders(ryogami-grains "sand_grains"
    GLSL "330,300es"
    PREFIX "/ryogami/grains"
    FILES sandgrain.vert sandgrain.frag
)
