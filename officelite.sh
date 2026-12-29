#!/usr/bin/env bash
# Build and run OfficeLite (the desktop app; the web version is web.sh).
#
#   ./officelite.sh [--excel|--word] [--edit] [file ...]   build, then open
#   ./officelite.sh --linux [app options] [file ...]       native Linux build instead
#   ./officelite.sh --windows [app options] [file ...]     Windows .exe (the WSL default)
#   ./officelite.sh --apple                                build for Apple Silicon only
#   ./officelite.sh --app [--install]                      build OfficeLite.app (on a Mac)
#   ./officelite.sh --install [--default]                  install for this user (Linux)
#   ./officelite.sh --uninstall                            take that install away again
#   ./officelite.sh --build                                build only, for this machine
#   ./officelite.sh --help                                 show this help
#
# Without a file, a small window asks which to start: WordLite or ExcelLite.
#
# Only the first option picks the build; the rest go to the app:
#   --excel   open the files as spreadsheets; with none, a blank workbook
#   --word    open the files as documents; with none, a blank document
#   --edit    open Word templates (.dotx, .dot) for editing, not as new documents
#   --        what follows is a file, even if its name starts with a dash
#
# An unknown option, or one that doesn't go with the others, stops the script
# before anything is built. A file that can't be opened is skipped with a
# warning; when none is left, nothing is opened.
#
# On macOS the default is a native build for this Mac's CPU (Apple Silicon or
# Intel), opened directly; it needs Xcode's command-line tools for CGO.
# --app builds bin/OfficeLite.app instead: an application like any other,
# for the Dock and Launchpad, that the Finder offers under Open With for
# documents and spreadsheets and can be made their default (Get Info, Open
# with, Change All). --app --install also copies it to /Applications, or to
# ~/Applications if that can't be written.
# On Linux, --install builds OfficeLite and installs it for this user, as
# desktop applications are: the program in ~/.local/lib/officelite, a
# command ~/.local/bin/officelite, its icon in the icon theme and an entry
# in the applications menu (GNOME, XFCE, KDE and the rest) with New
# Document and New Spreadsheet on its right-click menu. File managers
# (Files, Thunar, Dolphin) then offer it under Open With for documents
# and spreadsheets, where it can be made their default. --default makes it
# the default at once, for the Word, Excel and OpenDocument types (not for
# plain text, CSV or tab-separated files), so that a double-click and
# xdg-open open them in OfficeLite. On a Mac --install is --app --install.
# Under WSL the default is the native Windows .exe (no extra packages needed;
# it shows up as a normal Windows window). The Linux build needs the GUI
# development headers:
#   sudo apt install gcc pkg-config libwayland-dev libx11-dev libx11-xcb-dev \
#     libxkbcommon-x11-dev libgles2-mesa-dev libegl1-mesa-dev libffi-dev \
#     libxcursor-dev libvulkan-dev
set -euo pipefail

START_DIR=$(pwd) # files are named from here
cd "$(dirname "$0")"
ROOT=$(pwd)
SCRIPT="$ROOT/$(basename "$0")" # $0 may be relative to START_DIR
mkdir -p bin

target=windows
build_only=false
if ! grep -qi microsoft /proc/version 2>/dev/null; then
    target=linux # not WSL: build for this machine
fi
if [[ $(uname -s) == Darwin ]]; then
    target=mac
fi
# info says what the script is doing; warn and fail go to stderr, and fail
# ends the script.
info() { printf '%s\n' "$*"; }
warn() { printf 'warning: %s\n' "$*" >&2; }
fail() {
    printf 'error: %s\n' "$*" >&2
    printf 'Run ./officelite.sh --help for the options.\n' >&2
    exit 2
}

# lower prints its argument in lower case (a Mac's bash 3.2 has no ${x,,}).
lower() { printf '%s' "$1" | tr '[:upper:]' '[:lower:]'; }

# no_more_args stops the script when option $1 is followed by anything.
no_more_args() {
    local option=$1
    shift
    [[ $# -eq 0 ]] || fail "$option takes nothing after it, but got: $*"
}

make_default=false # --install --default
install_app=false  # --app --install
case "${1:-}" in
-h | --help | help)
    # The comment block at the top, without its "# ".
    awk 'NR > 1 && /^#/ { sub(/^# ?/, ""); print; next } NR > 1 { exit }' "$SCRIPT"
    exit 0
    ;;
--linux) target=linux; shift ;;
--windows) target=windows; shift ;;
--apple)
    target=apple
    shift
    no_more_args --apple "$@"
    ;;
--app)
    target=app
    shift
    if [[ ${1:-} == --install ]]; then
        install_app=true
        shift
        no_more_args "--app --install" "$@"
    fi
    [[ $# -eq 0 ]] || fail "--app takes only --install after it, but got: $*"
    ;;
--install)
    shift
    if [[ $(uname -s) == Darwin ]]; then
        target=app
        install_app=true
        [[ ${1:-} != --default ]] || fail "--default is for Linux; on a Mac choose OfficeLite with Get Info, Open with, Change All"
        no_more_args --install "$@"
    else
        target=install
        if [[ ${1:-} == --default ]]; then
            make_default=true
            shift
            no_more_args "--install --default" "$@"
        fi
        [[ $# -eq 0 ]] || fail "--install takes only --default after it, but got: $*"
    fi
    ;;
--uninstall)
    target=uninstall
    shift
    no_more_args --uninstall "$@"
    [[ $(uname -s) != Darwin ]] || fail "--uninstall is for Linux; on a Mac move OfficeLite.app to the Trash"
    ;;
--build)
    build_only=true
    shift
    no_more_args --build "$@"
    ;;
esac

# file_app names the app that opens file $1. OfficeLite looks inside the
# file; its extension (as in common/doctype) is enough for a message, and
# prints nothing when it isn't one OfficeLite knows.
file_app() {
    if [[ $forced_app ]]; then
        echo "$forced_app"
        return
    fi
    case "$(lower "$1")" in
    *.xlsx | *.xlsm | *.xltx | *.xltm | *.xls | *.xlt | *.csv | *.tsv | *.tab | *.numbers) echo ExcelLite ;;
    *.docx | *.docm | *.dotx | *.dotm | *.doc | *.dot | *.rtf | *.txt | *.odt | *.pages) echo WordLite ;;
    esac
}

# What is left are the app's options and the files to open, checked here so
# that a mistake shows before the build.
app_options=()
files=()
forced_app="" # WordLite or ExcelLite, when an option says which
edit=false
files_named=0
only_files=false # after --
for a in "$@"; do
    if ! $only_files; then
        case "$a" in
        --)
            only_files=true
            continue
            ;;
        --excel | --word)
            app=ExcelLite
            [[ $a == --excel ]] || app=WordLite
            [[ -z $forced_app || $forced_app == "$app" ]] || fail "--excel and --word can't be used together"
            forced_app=$app
            app_options+=("$a")
            continue
            ;;
        --edit)
            edit=true
            app_options+=("$a")
            continue
            ;;
        --linux | --windows | --apple | --app | --install | --uninstall | --build | --help | -h)
            fail "$a must be the first option"
            ;;
        --default) fail "--default goes with --install: ./officelite.sh --install --default" ;;
        -*) fail "unknown option: $a (for a file with that name, put -- before it)" ;;
        esac
    fi
    files_named=$((files_named + 1))
    if [[ -z $a ]]; then
        warn "skipping an empty file name"
        continue
    fi
    path=$a
    [[ $path == /* ]] || path="$START_DIR/$path"
    if [[ ! -e $path ]]; then
        warn "skipping $a: no such file"
    elif [[ -d $path ]]; then
        warn "skipping $a: it is a folder"
    elif [[ ! -r $path ]]; then
        warn "skipping $a: no permission to read it"
    else
        files+=("$path")
    fi
done
if [[ $files_named -gt 0 && ${#files[@]} -eq 0 ]]; then
    fail "none of the files named can be opened"
fi
if $edit && [[ ${#files[@]} -eq 0 ]]; then
    warn "--edit does nothing without a template to open"
fi
for f in ${files[@]+"${files[@]}"}; do
    if [[ -z $(file_app "$f") ]]; then
        warn "$(basename "$f") isn't a file type OfficeLite knows by name; it opens in ExcelLite unless its content says otherwise"
    fi
done

# announce says what is about to open.
announce() {
    local f app
    if [[ ${#files[@]} -eq 0 ]]; then
        if [[ $forced_app ]]; then
            info "Opening $forced_app"
        else
            info "Opening OfficeLite: choose WordLite or ExcelLite in its window"
        fi
        return
    fi
    for f in "${files[@]}"; do
        app=$(file_app "$f")
        info "Opening $(basename "$f") in ${app:-OfficeLite}"
    done
}

# The Linux install (--install, --uninstall): where each part goes.
data_home=${XDG_DATA_HOME:-$HOME/.local/share}
lib_dir="$HOME/.local/lib/officelite"
launcher="$HOME/.local/bin/officelite"
desktop_file="$data_home/applications/officelite.desktop"
icon_dir="$data_home/icons/hicolor"
# The file types OfficeLite opens (as in cmd/officelite/Info.plist), by
# their names in shared-mime-info. The ones before the line are made its
# default by --default; the text types after it are only offered.
office_types=(
    application/vnd.openxmlformats-officedocument.wordprocessingml.document
    application/vnd.ms-word.document.macroEnabled.12
    application/msword
    application/vnd.ms-word
    application/vnd.openxmlformats-officedocument.wordprocessingml.template
    application/vnd.ms-word.template.macroEnabled.12
    application/msword-template
    application/vnd.openxmlformats-officedocument.spreadsheetml.sheet
    application/vnd.ms-excel.sheet.macroEnabled.12
    application/vnd.ms-excel
    application/vnd.openxmlformats-officedocument.spreadsheetml.template
    application/vnd.ms-excel.template.macroEnabled.12
    application/vnd.oasis.opendocument.text
    application/rtf
    text/rtf
    application/vnd.apple.pages
    application/vnd.apple.numbers
)
text_types=(text/plain text/csv text/tab-separated-values)

# refresh_desktop tells the menus, file managers and icon theme about a
# change. Each tool is optional: without it the change shows at the next
# login instead.
refresh_desktop() {
    if command -v update-desktop-database >/dev/null; then
        update-desktop-database "$data_home/applications" 2>/dev/null || true
    fi
    if [[ -d $icon_dir ]] && command -v gtk-update-icon-cache >/dev/null; then
        gtk-update-icon-cache -f -t "$icon_dir" >/dev/null 2>&1 || true
    fi
}

if [[ $target == uninstall ]]; then
    info "Removing OfficeLite's install for $USER"
    rm -rf "$lib_dir"
    rm -f "$launcher" "$desktop_file"
    find "$icon_dir" -path '*/apps/officelite.png' -delete 2>/dev/null || true
    # Defaults and associations that name it go too, or file managers
    # keep a line for an application that's gone.
    apps_list="${XDG_CONFIG_HOME:-$HOME/.config}/mimeapps.list"
    if [[ -f $apps_list ]]; then
        sed -i -e '/=officelite\.desktop;\?$/d' -e 's/officelite\.desktop;//g' "$apps_list"
    fi
    refresh_desktop
    echo "removed OfficeLite's install for $USER"
    exit 0
elif [[ $target == install ]]; then
    if ! pkg-config --exists xkbcommon xkbcommon-x11 wayland-client egl glesv2 x11-xcb xcursor vulkan 2>/dev/null; then
        echo "Missing GUI headers for the Linux build. Install them with:" >&2
        sed -n '/^#.*sudo apt install/,/^#.*libvulkan-dev/p' "$SCRIPT" | sed 's/^#//' >&2
        exit 1
    fi
    # The defaults as they are, before the new entry is there: where no
    # program was chosen for a type, the desktop takes the entry found
    # first, which would be this one, so they are written down after.
    declare -A before
    if command -v xdg-mime >/dev/null; then
        for t in "${office_types[@]}" "${text_types[@]}"; do
            before[$t]=$(xdg-mime query default "$t" 2>/dev/null || true)
        done
    fi
    mkdir -p "$lib_dir" "$(dirname "$launcher")" "$(dirname "$desktop_file")" "$icon_dir"
    # The app ID names the window to the desktop (the X11 class, the
    # Wayland app_id), which matches it to officelite.desktop for its
    # icon and its place in the dock. Built to a new name and moved into
    # place, so a running OfficeLite keeps its own file.
    info "Building OfficeLite for Linux"
    go build -ldflags "-X gioui.org/app.ID=officelite" -o "$lib_dir/officelite.new" ./cmd/officelite
    mv -f "$lib_dir/officelite.new" "$lib_dir/officelite"
    # The command sets software rendering unless asked otherwise, as the
    # Linux run above does.
    cat >"$launcher" <<EOF
#!/bin/sh
# OfficeLite, installed by officelite.sh --install.
export LIBGL_ALWAYS_SOFTWARE="\${LIBGL_ALWAYS_SOFTWARE:-1}"
exec "$lib_dir/officelite" "\$@"
EOF
    chmod 755 "$launcher"
    go run ./cmd/mkicon -hicolor "$icon_dir"
    mime=$(printf '%s;' "${office_types[@]}" "${text_types[@]}")
    cat >"$desktop_file" <<EOF
[Desktop Entry]
Type=Application
Name=OfficeLite
GenericName=Documents and Spreadsheets
Comment=WordLite for documents and ExcelLite for spreadsheets
Exec="$launcher" %F
Icon=officelite
Terminal=false
Categories=Office;WordProcessor;Spreadsheet;
Keywords=word;excel;document;spreadsheet;docx;xlsx;
MimeType=$mime
StartupWMClass=officelite
Actions=new-document;new-spreadsheet;

[Desktop Action new-document]
Name=New Document
Exec="$launcher" --word

[Desktop Action new-spreadsheet]
Name=New Spreadsheet
Exec="$launcher" --excel
EOF
    if command -v desktop-file-validate >/dev/null; then
        desktop-file-validate "$desktop_file" || true
    fi
    refresh_desktop
    if command -v xdg-mime >/dev/null; then
        # Only --default changes what opens a file; otherwise each type
        # keeps the program it had.
        keep=("${text_types[@]}")
        $make_default || keep+=("${office_types[@]}")
        for t in "${keep[@]}"; do
            p=${before[$t]:-}
            if [[ -n $p && $p != officelite.desktop ]]; then
                xdg-mime default "$p" "$t"
            fi
        done
        if $make_default; then
            xdg-mime default officelite.desktop "${office_types[@]}"
        fi
    elif $make_default; then
        warn "no xdg-mime, so OfficeLite isn't the default; choose it under Open With"
    fi
    echo "installed OfficeLite $(sed -n 's/^const Version = "\(.*\)"$/\1/p' common/version/version.go) for $USER: $launcher"
    case ":$PATH:" in
    *":$(dirname "$launcher"):"*) ;;
    *) echo "note: $(dirname "$launcher") isn't on PATH; the menu entry works anyway" ;;
    esac
    $make_default || echo "To open documents in it by default, run this again with --install --default, or choose it under Open With."
    exit 0
elif [[ $target == app ]]; then
    if [[ $(uname -s) != Darwin ]]; then
        echo "--app builds a Mac application and must be run on a Mac." >&2
        exit 1
    fi
    bundle="$ROOT/bin/OfficeLite.app"
    rm -rf "$bundle"
    mkdir -p "$bundle/Contents/MacOS" "$bundle/Contents/Resources"
    info "Building OfficeLite.app"
    CGO_ENABLED=1 go build -o "$bundle/Contents/MacOS/OfficeLite" ./cmd/officelite
    cp cmd/officelite/officelite.icns "$bundle/Contents/Resources/OfficeLite.icns"
    ver=$(sed -n 's/^const Version = "\(.*\)"$/\1/p' common/version/version.go)
    sed "s/@VERSION@/$ver/g" cmd/officelite/Info.plist >"$bundle/Contents/Info.plist"
    printf 'APPL????' >"$bundle/Contents/PkgInfo"
    # Signed for this Mac only ("ad hoc"): enough to run where it was
    # built. Giving the application to someone else needs a Developer ID
    # signature and Apple's notarization.
    codesign --force --sign - "$bundle" >/dev/null 2>&1 || warn "could not sign $bundle"
    echo "built $bundle"
    if $install_app; then
        dest=/Applications
        [[ -w $dest ]] || dest="$HOME/Applications"
        mkdir -p "$dest"
        rm -rf "$dest/OfficeLite.app"
        cp -R "$bundle" "$dest/"
        # Tell the system about it now, so that Open With lists it at once.
        /System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister -f "$dest/OfficeLite.app" >/dev/null 2>&1 || true
        echo "installed $dest/OfficeLite.app"
    else
        echo "Open it from the Finder, or run this again with --install to put it in Applications."
    fi
    exit 0
elif [[ $target == apple ]]; then
    if [[ $(go env GOOS) != darwin ]]; then
        echo "--apple requires macOS and its Apple SDK to build for Apple Silicon." >&2
        exit 1
    fi
    exe="$ROOT/bin/OfficeLite-Apple-Silicon"
    info "Building OfficeLite for Apple Silicon"
    GOOS=darwin GOARCH=arm64 go build -o "$exe" ./cmd/officelite
    echo "built $exe"
    exit 0
elif [[ $target == mac ]]; then
    case $(uname -m) in
    arm64) exe="$ROOT/bin/OfficeLite-Apple-Silicon" ;;
    *) exe="$ROOT/bin/OfficeLite-Intel" ;;
    esac
    info "Building OfficeLite for this Mac"
    CGO_ENABLED=1 go build -o "$exe" ./cmd/officelite
    $build_only && { echo "built $exe"; exit 0; }
    announce
    exec "$exe" ${app_options[@]+"${app_options[@]}"} -- ${files[@]+"${files[@]}"}
elif [[ $target == windows ]]; then
    exe="$ROOT/bin/OfficeLite.exe"
    info "Building OfficeLite for Windows"
    GOOS=windows GOARCH=amd64 go build -ldflags "-H windowsgui" -o "$exe" ./cmd/officelite
    $build_only && { echo "built $exe"; exit 0; }
    if ! command -v wslpath >/dev/null; then
        echo "built $exe"
        warn "this isn't WSL, so the Windows program can't be opened here"
        exit 0
    fi
    args=()
    for f in ${files[@]+"${files[@]}"}; do
        args+=("$(wslpath -w "$(realpath "$f")")")
    done
    announce
    # Detach so the terminal is free while the windows are open.
    (cd /mnt/c && setsid "$exe" ${app_options[@]+"${app_options[@]}"} -- ${args[@]+"${args[@]}"} >/dev/null 2>&1 &)
else
    if ! pkg-config --exists xkbcommon xkbcommon-x11 wayland-client egl glesv2 x11-xcb xcursor vulkan 2>/dev/null; then
        echo "Missing GUI headers for the Linux build. Install them with:" >&2
        sed -n '/^#.*sudo apt install/,/^#.*libvulkan-dev/p' "$SCRIPT" | sed 's/^#//' >&2
        exit 1
    fi
    exe="$ROOT/bin/officelite"
    info "Building OfficeLite for Linux"
    go build -o "$exe" ./cmd/officelite
    echo "For hardware rendering, run with: LIBGL_ALWAYS_SOFTWARE=0 ./officelite.sh --linux"
    $build_only && { echo "built $exe"; exit 0; }
    # Under WSL, borrow the Windows fonts (Calibri, Segoe UI, ...).
    if [[ -d /mnt/c/Windows/Fonts ]]; then
        export OFFICELITE_FONTS="${OFFICELITE_FONTS:+$OFFICELITE_FONTS:}/mnt/c/Windows/Fonts"
    fi
    # Avoid Mesa's DRI3 device warning on Linux displays without DRI3.
    # Preserve an explicit setting for systems that support hardware rendering.
    export LIBGL_ALWAYS_SOFTWARE="${LIBGL_ALWAYS_SOFTWARE:-1}"
    announce
    exec "$exe" ${app_options[@]+"${app_options[@]}"} -- ${files[@]+"${files[@]}"}
fi
