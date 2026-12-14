#!/usr/bin/env python3
"""
Generates MapleLane.xcodeproj from whatever is on disk.

Why this exists: XcodeGen and Tuist both need a Homebrew bottle that does not
exist for macOS 12 on Intel, so this script fills the same role with nothing
but the Python that ships with macOS. Add a Swift file, re-run this, and the
project picks it up. Never hand-edit the generated .xcodeproj.

    python3 Tools/generate_project.py
"""

import hashlib
import os
import shutil

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
NAME = "MapleLane"
BUNDLE_ID = "ca.maplelane.app"
DEPLOYMENT_TARGET = "16.0"
SWIFT_VERSION = "5.7"

FILE_TYPES = {
    ".swift": "sourcecode.swift",
    ".plist": "text.plist.xml",
    ".xcassets": "folder.assetcatalog",
    ".md": "net.daringfireball.markdown",
    ".xcframework": "wrapper.xcframework",
    ".bundle": "wrapper.plug-in",
}

# Google Maps SDK for iOS, linked only if someone has fetched it.
#
# 8.3.1 is the last release that builds with Xcode 14, which is the last
# Xcode this hardware can run. Newer releases need Xcode 15, 16 or 26. This
# only affects *drawing* a map: routes come from the Routes API on the
# server, which is versioned separately and unaffected.
#
# Not committed — 85 MB of binary — so `Tools/fetch_google_maps.sh` pulls it
# and this script links it if it is there. Without it the app still builds
# and the Google renderer says it is not linked.
GOOGLE_MAPS_DIR = "Vendor/GoogleMaps-8.3.1"
GOOGLE_MAPS_FRAMEWORKS = [
    GOOGLE_MAPS_DIR + "/Maps/Frameworks/GoogleMaps.xcframework",
    GOOGLE_MAPS_DIR + "/Maps/Frameworks/GoogleMapsCore.xcframework",
    GOOGLE_MAPS_DIR + "/Base/Frameworks/GoogleMapsBase.xcframework",
]
GOOGLE_MAPS_BUNDLE = GOOGLE_MAPS_DIR + "/Maps/Resources/GoogleMapsResources/GoogleMaps.bundle"

# The SDK is Objective-C and links against these by name.
GOOGLE_MAPS_SYSTEM_FRAMEWORKS = [
    "Accelerate", "CoreData", "CoreGraphics", "CoreImage", "CoreLocation",
    "CoreTelephony", "CoreText", "GLKit", "ImageIO", "Metal", "OpenGLES",
    "QuartzCore", "SystemConfiguration", "UIKit",
]

# Where the API key is read from, and where it is written to. Both are
# gitignored: a key in a repository is a key on somebody's bill the first
# time the repository is cloned.
MAPS_KEY_FILE = "Secrets/maps.key"
MAPS_KEY_SOURCE = "Sources/Generated/MapsAPIKey.swift"


def uid(key):
    """Stable 24-char identifier so regenerating produces a minimal diff."""
    return hashlib.md5(key.encode("utf-8")).hexdigest()[:24].upper()


class Node:
    """A folder in the generated group tree."""

    def __init__(self, name, path):
        self.name = name
        self.path = path
        self.children = {}
        self.files = []


def collect(rel_root):
    """Walk a directory into a Node tree, treating .xcassets as a leaf."""
    abs_root = os.path.join(ROOT, rel_root)
    root = Node(os.path.basename(rel_root), rel_root)
    if not os.path.isdir(abs_root):
        return root

    for dirpath, dirnames, filenames in os.walk(abs_root):
        rel = os.path.relpath(dirpath, abs_root)
        if rel == ".":
            node = root
            parts = []
        else:
            parts = rel.split(os.sep)
            if any(p.endswith(".xcassets") for p in parts):
                continue
            node = root
            for part in parts:
                node = node.children.setdefault(part, Node(part, os.path.join(node.path, part)))

        for d in sorted(dirnames):
            if d.endswith(".xcassets"):
                node.files.append(os.path.join(dirpath, d))

        for f in sorted(filenames):
            if f.startswith("."):
                continue
            if os.path.splitext(f)[1] in FILE_TYPES:
                node.files.append(os.path.join(dirpath, f))

    return root


def all_files(node):
    out = list(node.files)
    for child in node.children.values():
        out.extend(all_files(child))
    return out


objects = []


def emit(line):
    objects.append(line)


def file_ref(abs_path):
    rel = os.path.relpath(abs_path, ROOT)
    base = os.path.basename(abs_path)
    ext = os.path.splitext(base)[1]
    ftype = FILE_TYPES.get(ext, "text")
    ref = uid("fileref:" + rel)
    emit('\t\t%s /* %s */ = {isa = PBXFileReference; lastKnownFileType = %s; path = "%s"; sourceTree = "<group>"; };'
         % (ref, base, ftype, base))
    return ref


def build_file(abs_path, phase):
    rel = os.path.relpath(abs_path, ROOT)
    base = os.path.basename(abs_path)
    bf = uid("buildfile:%s:%s" % (phase, rel))
    emit('\t\t%s /* %s in %s */ = {isa = PBXBuildFile; fileRef = %s /* %s */; };'
         % (bf, base, phase, uid("fileref:" + rel), base))
    return bf


def vendor_file_ref(abs_path):
    """A file reference carrying its full path from the project root.

    `file_ref` emits a bare basename resolved against the enclosing group,
    which is right for sources laid out under Sources/. The vendored
    frameworks sit outside that tree and belong to no group, so they are
    anchored to SOURCE_ROOT instead — otherwise Xcode looks for
    GoogleMaps.xcframework beside the project file and says it is missing.
    """
    rel = os.path.relpath(abs_path, ROOT)
    base = os.path.basename(abs_path)
    ext = os.path.splitext(base)[1]
    ftype = FILE_TYPES.get(ext, "text")
    ref = uid("fileref:" + rel)
    emit('\t\t%s /* %s */ = {isa = PBXFileReference; lastKnownFileType = %s; '
         'name = "%s"; path = "%s"; sourceTree = SOURCE_ROOT; };'
         % (ref, base, ftype, base, rel))
    return ref



def emit_group(node, is_root=False):
    children = []
    for key in sorted(node.children):
        children.append((key, emit_group(node.children[key])))
    for f in node.files:
        rel = os.path.relpath(f, ROOT)
        children.append((os.path.basename(f), uid("fileref:" + rel)))

    gid = uid("group:" + node.path)
    kids = "".join('\n\t\t\t\t%s /* %s */,' % (cid, cname) for cname, cid in children)
    emit('\t\t%s /* %s */ = {\n\t\t\tisa = PBXGroup;\n\t\t\tchildren = (%s\n\t\t\t);\n'
         '\t\t\tpath = %s;\n\t\t\tsourceTree = "<group>";\n\t\t};'
         % (gid, node.name, kids, node.name))
    return gid


def write_maps_key():
    """Writes the API key into a gitignored Swift file.

    The same arrangement as Android's local.properties: the key lives in one
    ignored file, the generated source that carries it is ignored too, and a
    fresh clone has neither. Absent, the app compiles with an empty key and
    says on screen that the key is missing — which beats Google's grey grid,
    because a grey grid looks like a broken app rather than an unconfigured
    one.
    """
    key = ""
    key_path = os.path.join(ROOT, MAPS_KEY_FILE)
    if os.path.isfile(key_path):
        with open(key_path) as handle:
            key = handle.read().strip()

    out_path = os.path.join(ROOT, MAPS_KEY_SOURCE)
    os.makedirs(os.path.dirname(out_path), exist_ok=True)
    body = (
        "// Generated by Tools/generate_project.py. Do not edit, do not commit.\n"
        "//\n"
        "// The value comes from %s, which is gitignored. Both this file and\n"
        "// that one are absent from a fresh clone.\n"
        "enum MapsAPIKey {\n"
        "    static let value = \"%s\"\n"
        "    static var isPresent: Bool { !value.isEmpty }\n"
        "}\n" % (MAPS_KEY_FILE, key)
    )
    existing = ""
    if os.path.isfile(out_path):
        with open(out_path) as handle:
            existing = handle.read()
    if existing != body:
        with open(out_path, "w") as handle:
            handle.write(body)
    return bool(key)


def main():
    has_google_maps = all(
        os.path.isdir(os.path.join(ROOT, f)) for f in GOOGLE_MAPS_FRAMEWORKS
    )
    has_key = write_maps_key()

    sources = collect("Sources")
    tests = collect("Tests")

    source_files = all_files(sources)
    test_files = all_files(tests)

    swift_sources = [f for f in source_files if f.endswith(".swift")]
    resources = [f for f in source_files if f.endswith(".xcassets")]
    info_plist = next((f for f in source_files if os.path.basename(f) == "Info.plist"), None)

    # Every source compiles into the test bundle, so domain *and* view model
    # tests run without launching the app in a simulator.
    #
    # The one exclusion is MapleLaneApp.swift: it carries @main, and a second
    # entry point in the test bundle fails to link. Picking layers one by one
    # was tried and is a trap — a view model drags in its view, which drags in
    # the design system, and the list goes stale the first time anyone adds a
    # folder.
    #
    # GoogleRouteMapView.swift is excluded for a different reason: it imports
    # GoogleMaps, and the test target deliberately does not link an 85 MB
    # binary framework to run domain tests. It is guarded by #if GOOGLE_MAPS,
    # which the test target never defines, so nothing else has to change.
    not_testable = {"MapleLaneApp.swift", "GoogleRouteMapView.swift"}
    testable = [f for f in swift_sources
                if os.path.basename(f) not in not_testable]

    for f in source_files + test_files:
        file_ref(f)

    # Google Maps, when fetched. Three XCFrameworks and one resource bundle.
    # Linked, never embedded. These are *static* frameworks — the binaries
    # are Mach-O objects and the bundles carry no Info.plist — so their code
    # ends up inside the app binary at link time. Adding them to an embed
    # phase copies a bundle that installd then rejects for the missing
    # Info.plist, which is a confusing way to find this out.
    google_link_phase, google_resource_phase = [], []
    if has_google_maps:
        for rel in GOOGLE_MAPS_FRAMEWORKS:
            abs_path = os.path.join(ROOT, rel)
            vendor_file_ref(abs_path)
            google_link_phase.append(build_file(abs_path, "Frameworks"))
        bundle = os.path.join(ROOT, GOOGLE_MAPS_BUNDLE)
        if os.path.isdir(bundle):
            vendor_file_ref(bundle)
            google_resource_phase.append(build_file(bundle, "Resources"))

    app_sources_phase = [build_file(f, "Sources") for f in swift_sources]
    app_resources_phase = [build_file(f, "Resources") for f in resources]
    test_sources_phase = ([build_file(f, "TestSources") for f in test_files if f.endswith(".swift")]
                          + [build_file(f, "TestSources") for f in testable])

    # Products
    app_ref = uid("product:app")
    test_ref = uid("product:tests")
    emit('\t\t%s /* %s.app */ = {isa = PBXFileReference; explicitFileType = wrapper.application; '
         'includeInIndex = 0; path = %s.app; sourceTree = BUILT_PRODUCTS_DIR; };' % (app_ref, NAME, NAME))
    emit('\t\t%s /* %sTests.xctest */ = {isa = PBXFileReference; explicitFileType = wrapper.cfbundle; '
         'includeInIndex = 0; path = %sTests.xctest; sourceTree = BUILT_PRODUCTS_DIR; };' % (test_ref, NAME, NAME))

    sources_group = emit_group(sources)
    tests_group = emit_group(tests)

    products_group = uid("group:Products")
    emit('\t\t%s /* Products */ = {\n\t\t\tisa = PBXGroup;\n\t\t\tchildren = ('
         '\n\t\t\t\t%s /* %s.app */,\n\t\t\t\t%s /* %sTests.xctest */,\n\t\t\t);'
         '\n\t\t\tname = Products;\n\t\t\tsourceTree = "<group>";\n\t\t};'
         % (products_group, app_ref, NAME, test_ref, NAME))

    main_group = uid("group:main")
    emit('\t\t%s = {\n\t\t\tisa = PBXGroup;\n\t\t\tchildren = ('
         '\n\t\t\t\t%s /* Sources */,\n\t\t\t\t%s /* Tests */,\n\t\t\t\t%s /* Products */,\n\t\t\t);'
         '\n\t\t\tsourceTree = "<group>";\n\t\t};' % (main_group, sources_group, tests_group, products_group))

    # Build phases
    def phase(isa, pid, files, comment):
        listing = "".join('\n\t\t\t\t%s,' % f for f in files)
        emit('\t\t%s /* %s */ = {\n\t\t\tisa = %s;\n\t\t\tbuildActionMask = 2147483647;'
             '\n\t\t\tfiles = (%s\n\t\t\t);\n\t\t\trunOnlyForDeploymentPostprocessing = 0;\n\t\t};'
             % (pid, comment, isa, listing))

    app_src = uid("phase:app:sources")
    app_res = uid("phase:app:resources")
    app_fw = uid("phase:app:frameworks")
    test_src = uid("phase:test:sources")
    test_fw = uid("phase:test:frameworks")

    phase("PBXSourcesBuildPhase", app_src, app_sources_phase, "Sources")
    phase("PBXResourcesBuildPhase", app_res,
          app_resources_phase + google_resource_phase, "Resources")
    phase("PBXFrameworksBuildPhase", app_fw, google_link_phase, "Frameworks")
    phase("PBXSourcesBuildPhase", test_src, test_sources_phase, "Sources")
    phase("PBXFrameworksBuildPhase", test_fw, [], "Frameworks")

    # Build configurations
    def config(cid, name, settings, comment):
        body = "".join('\n\t\t\t\t%s = %s;' % (k, v) for k, v in settings)
        emit('\t\t%s /* %s */ = {\n\t\t\tisa = XCBuildConfiguration;\n\t\t\tbuildSettings = {%s\n\t\t\t};'
             '\n\t\t\tname = %s;\n\t\t};' % (cid, comment, body, name))

    common_project = [
        ("ALWAYS_SEARCH_USER_PATHS", "NO"),
        ("CLANG_ENABLE_MODULES", "YES"),
        ("CLANG_ENABLE_OBJC_ARC", "YES"),
        ("COPY_PHASE_STRIP", "NO"),
        ("ENABLE_STRICT_OBJC_MSGSEND", "YES"),
        ("GCC_C_LANGUAGE_STANDARD", "gnu11"),
        ("IPHONEOS_DEPLOYMENT_TARGET", DEPLOYMENT_TARGET),
        ("SDKROOT", "iphoneos"),
        ("SWIFT_VERSION", SWIFT_VERSION),
        ("CODE_SIGNING_REQUIRED", "NO"),
        ("CODE_SIGNING_ALLOWED", "NO"),
        ("CODE_SIGN_IDENTITY", '""'),
    ]
    proj_debug = common_project + [
        ("DEBUG_INFORMATION_FORMAT", "dwarf"),
        ("ENABLE_TESTABILITY", "YES"),
        ("GCC_OPTIMIZATION_LEVEL", "0"),
        ("ONLY_ACTIVE_ARCH", "YES"),
        ("SWIFT_ACTIVE_COMPILATION_CONDITIONS", "DEBUG"),
        ("SWIFT_OPTIMIZATION_LEVEL", '"-Onone"'),
    ]
    proj_release = common_project + [
        ("DEBUG_INFORMATION_FORMAT", '"dwarf-with-dsym"'),
        ("ENABLE_NS_ASSERTIONS", "NO"),
        ("SWIFT_COMPILATION_MODE", "wholemodule"),
        ("SWIFT_OPTIMIZATION_LEVEL", '"-O"'),
        ("VALIDATE_PRODUCT", "YES"),
    ]

    plist_rel = os.path.relpath(info_plist, ROOT) if info_plist else ""
    app_settings = [
        ("ASSETCATALOG_COMPILER_APPICON_NAME", "AppIcon"),
        ("ASSETCATALOG_COMPILER_GLOBAL_ACCENT_COLOR_NAME", "AccentColor"),
        ("CURRENT_PROJECT_VERSION", "1"),
        ("GENERATE_INFOPLIST_FILE", "NO"),
        ("INFOPLIST_FILE", '"%s"' % plist_rel),
        ("MARKETING_VERSION", "0.1.0"),
        ("PRODUCT_BUNDLE_IDENTIFIER", BUNDLE_ID),
        ("PRODUCT_NAME", '"$(TARGET_NAME)"'),
        ("SWIFT_EMIT_LOC_STRINGS", "YES"),
        ("TARGETED_DEVICE_FAMILY", '"1,2"'),
    ]
    if has_google_maps:
        search = " ".join(
            '"$(SRCROOT)/%s"' % os.path.dirname(f) for f in GOOGLE_MAPS_FRAMEWORKS)
        app_settings += [
            ("FRAMEWORK_SEARCH_PATHS", '"$(inherited) %s"' % search.replace('"', '\\"')),
            # The SDK is Objective-C++ and pulls in zlib.
            ("OTHER_LDFLAGS", '"$(inherited) -ObjC -lc++ -lz"'),
            # Gates every Google-specific file and branch, so a checkout
            # without the SDK compiles the same sources untouched.
            ("SWIFT_ACTIVE_COMPILATION_CONDITIONS",
             '"$(inherited) GOOGLE_MAPS"'),
        ]

    test_settings = [
        ("CURRENT_PROJECT_VERSION", "1"),
        ("GENERATE_INFOPLIST_FILE", "YES"),
        ("MARKETING_VERSION", "0.1.0"),
        ("PRODUCT_BUNDLE_IDENTIFIER", BUNDLE_ID + ".tests"),
        ("PRODUCT_NAME", '"$(TARGET_NAME)"'),
        ("TARGETED_DEVICE_FAMILY", '"1,2"'),
    ]

    c_pd, c_pr = uid("cfg:proj:debug"), uid("cfg:proj:release")
    c_ad, c_ar = uid("cfg:app:debug"), uid("cfg:app:release")
    c_td, c_tr = uid("cfg:test:debug"), uid("cfg:test:release")

    config(c_pd, "Debug", proj_debug, "Debug")
    config(c_pr, "Release", proj_release, "Release")
    config(c_ad, "Debug", app_settings, "Debug")
    config(c_ar, "Release", app_settings, "Release")
    config(c_td, "Debug", test_settings, "Debug")
    config(c_tr, "Release", test_settings, "Release")

    def conf_list(lid, debug, release, comment):
        emit('\t\t%s /* Build configuration list for %s */ = {\n\t\t\tisa = XCConfigurationList;'
             '\n\t\t\tbuildConfigurations = (\n\t\t\t\t%s /* Debug */,\n\t\t\t\t%s /* Release */,\n\t\t\t);'
             '\n\t\t\tdefaultConfigurationIsVisible = 0;\n\t\t\tdefaultConfigurationName = Release;\n\t\t};'
             % (lid, comment, debug, release))

    l_proj, l_app, l_test = uid("cfglist:proj"), uid("cfglist:app"), uid("cfglist:test")
    conf_list(l_proj, c_pd, c_pr, "PBXProject")
    conf_list(l_app, c_ad, c_ar, "PBXNativeTarget app")
    conf_list(l_test, c_td, c_tr, "PBXNativeTarget tests")

    # Targets
    app_target = uid("target:app")
    test_target = uid("target:tests")
    project_id = uid("project")

    emit('\t\t%s /* %s */ = {\n\t\t\tisa = PBXNativeTarget;\n\t\t\tbuildConfigurationList = %s;'
         '\n\t\t\tbuildPhases = (\n\t\t\t\t%s /* Sources */,\n\t\t\t\t%s /* Frameworks */,'
         '\n\t\t\t\t%s /* Resources */,\n\t\t\t);\n\t\t\tbuildRules = (\n\t\t\t);'
         '\n\t\t\tdependencies = (\n\t\t\t);\n\t\t\tname = %s;\n\t\t\tproductName = %s;'
         '\n\t\t\tproductReference = %s /* %s.app */;\n\t\t\tproductType = "com.apple.product-type.application";\n\t\t};'
         % (app_target, NAME, l_app, app_src, app_fw, app_res, NAME, NAME, app_ref, NAME))

    emit('\t\t%s /* %sTests */ = {\n\t\t\tisa = PBXNativeTarget;\n\t\t\tbuildConfigurationList = %s;'
         '\n\t\t\tbuildPhases = (\n\t\t\t\t%s /* Sources */,\n\t\t\t\t%s /* Frameworks */,\n\t\t\t);'
         '\n\t\t\tbuildRules = (\n\t\t\t);\n\t\t\tdependencies = (\n\t\t\t);\n\t\t\tname = %sTests;'
         '\n\t\t\tproductName = %sTests;\n\t\t\tproductReference = %s /* %sTests.xctest */;'
         '\n\t\t\tproductType = "com.apple.product-type.bundle.unit-test";\n\t\t};'
         % (test_target, NAME, l_test, test_src, test_fw, NAME, NAME, test_ref, NAME))

    emit('\t\t%s /* Project object */ = {\n\t\t\tisa = PBXProject;\n\t\t\tattributes = {'
         '\n\t\t\t\tBuildIndependentTargetsInParallel = 1;\n\t\t\t\tLastSwiftUpdateCheck = 1420;'
         '\n\t\t\t\tLastUpgradeCheck = 1420;\n\t\t\t};\n\t\t\tbuildConfigurationList = %s;'
         '\n\t\t\tcompatibilityVersion = "Xcode 14.0";\n\t\t\tdevelopmentRegion = en;'
         '\n\t\t\thasScannedForEncodings = 0;\n\t\t\tknownRegions = (\n\t\t\t\ten,\n\t\t\t\tBase,\n\t\t\t);'
         '\n\t\t\tmainGroup = %s;\n\t\t\tproductRefGroup = %s /* Products */;'
         '\n\t\t\tprojectDirPath = "";\n\t\t\tprojectRoot = "";\n\t\t\ttargets = ('
         '\n\t\t\t\t%s /* %s */,\n\t\t\t\t%s /* %sTests */,\n\t\t\t);\n\t\t};'
         % (project_id, l_proj, main_group, products_group, app_target, NAME, test_target, NAME))

    pbxproj = ("// !$*UTF8*$!\n{\n\tarchiveVersion = 1;\n\tclasses = {\n\t};\n\tobjectVersion = 56;\n"
               "\tobjects = {\n\n" + "\n".join(sorted(objects)) + "\n\n\t};\n\trootObject = "
               + project_id + " /* Project object */;\n}\n")

    out_dir = os.path.join(ROOT, NAME + ".xcodeproj")
    if os.path.isdir(out_dir):
        shutil.rmtree(out_dir)
    os.makedirs(out_dir)
    with open(os.path.join(out_dir, "project.pbxproj"), "w") as handle:
        handle.write(pbxproj)

    print("Generated %s.xcodeproj" % NAME)
    print("  app sources : %d" % len(swift_sources))
    print("  resources   : %d" % len(resources))
    print("  test sources: %d" % len([f for f in test_files if f.endswith('.swift')]))


if __name__ == "__main__":
    main()
