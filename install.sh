#!/bin/bash

# 颜色定义
Green="\033[32m"        # 绿色
Red="\033[31m"          # 红色
Yellow="\033[0;33m"     # 黄色
Blue="\033[0;34m"       # 蓝色
Plain="\033[0m"         # 重置颜色
Green_background="\033[42;37m"  # 绿底
Red_background="\033[41;37m"    # 红底
Yellow_globa="\033[43;37m"      # 黄底
Blue_globa="\033[44;37m"        # 蓝底

# 状态提示
Info="${Green}[信息]${Plain}"
Error="${Red}[错误]${Plain}"
Warning="${Yellow}[警告]${Plain}"
Success="${Green}[成功]${Plain}"
Tip="${Yellow}[提示]${Plain}"

# check root
[[ $EUID -ne 0 ]] && echo -e "${Error} 请以root权限运行此脚本 \n " && exit 1

check_arch(){
    arch=$(arch)
    if [[ $arch == "x86_64" || $arch == "x64" || $arch == "amd64" ]]; then
        arch="amd64"
    elif [[ $arch == i*86 || $arch == "x86" ]]; then
        arch="386"
    elif [[ $arch == "aarch64" || $arch == "arm64" || $arch == armv8* ]]; then
        arch="arm64"
    elif [[ $arch == "armv7l" || $arch == "armv7" ]]; then
        arch="armv7"
    elif [[ $arch == "armv6l" || $arch == "armv6" ]]; then
        arch="armv6"
    elif [[ $arch == armv5* ]]; then
        arch="armv5"
    elif [[ $arch == "s390x" ]]; then
        arch="s390x"
    else
        echo -e "${Error} 检测到您的架构不支持，请联系作者！${Plain}"
        exit 1
    fi

    echo -e "${Info} 架构: ${Green}${arch}${Plain}"
}

check_release(){
    if [[ -e /etc/os-release ]]; then
        . /etc/os-release
        release=$ID
    elif [[ -e /usr/lib/os-release ]]; then
        . /usr/lib/os-release
        release=$ID
    fi
    os_version=${VERSION_ID%%.*}
    local minor=0
    if [[ "$VERSION_ID" == *.* ]]; then
        minor=${VERSION_ID#*.}
        minor=${minor%%.*}
    fi

    if [[ "${release}" == "arch" ]]; then
        echo -e "${Info} 您的系统是 Arch Linux${Plain}"
    elif [[ "${release}" == "parch" ]]; then
        echo -e "${Info} 您的系统是 Parch linux${Plain}"
    elif [[ "${release}" == "manjaro" ]]; then
        echo -e "${Info} 您的系统是 Manjaro${Plain}"
    elif [[ "${release}" == "armbian" ]]; then
        echo -e "${Info} 您的系统是 Armbian${Plain}"
    elif [[ "${release}" == "opensuse-tumbleweed" ]]; then
        echo -e "${Info} 您的系统是 OpenSUSE Tumbleweed${Plain}"
    elif [[ "${release}" == "centos" ]]; then
        if [[ ${os_version} -lt 9 ]]; then
            echo -e "${Error} 请使用CentOS 9或以上版本!${Plain}\n" && exit 1
        fi
    elif [[ "${release}" == "ubuntu" ]]; then
        if [[ ${os_version} -lt 22 ]]; then
            echo -e "${Error} 请使用Ubuntu 22或以上版本!${Plain}\n" && exit 1
        fi
    elif [[ "${release}" == "rhel" ]]; then
        echo -e "${Info} 您的系统是 Red Hat Enterprise Linux${Plain}"
    elif [[ "${release}" == "fedora" ]]; then
        if [[ ${os_version} -lt 36 ]]; then
            echo -e "${Error} 请使用Fedora 36或以上版本!${Plain}\n" && exit 1
        fi
    elif [[ "${release}" == "debian" ]]; then
        if [[ ${os_version} -lt 11 ]]; then
            echo -e "${Error} 请使用Debian 12或以上版本!${Plain}\n" && exit 1
        fi
    elif [[ "${release}" == "almalinux" ]]; then
        if (( os_version < 9 || (os_version == 9 && 10#$minor < 5) )); then
            echo -e "${Error} 请使用AlmaLinux 9.5或以上版本!${Plain}\n" && exit 1
        fi
    elif [[ "${release}" == "rocky" ]]; then
        if (( os_version < 9 || (os_version == 9 && 10#$minor < 5) )); then
            echo -e "${Error} 请使用Rocky Linux 9.5或以上版本!${Plain}\n" && exit 1
        fi
    elif [[ "${release}" == "ol" ]]; then
        if [[ ${os_version} -lt 8 ]]; then
            echo -e "${Error} 请使用Oracle Linux 8或以上版本!${Plain}\n" && exit 1
        fi
    else
        echo -e "${Error} 您的操作系统不支持此脚本.${Plain}\n"
        echo "请确保您正在使用以下受支持的操作系统之一:"
        echo "- Ubuntu 22.04+"
        echo "- Debian 12+"
        echo "- CentOS 9+"
        echo "- Fedora 36+"
        echo "- Red Hat Enterprise Linux"
        echo "- Arch Linux"
        echo "- Parch Linux"
        echo "- Manjaro"
        echo "- Armbian"
        echo "- AlmaLinux 9.5+"
        echo "- Rocky Linux 9.5+"
        echo "- Oracle Linux 8+"
        echo "- OpenSUSE Tumbleweed"
        exit 1
    fi
}

check_pmc(){
    check_release
    if [[ "$release" == "debian" || "$release" == "ubuntu" || "$release" == "kali" || "$release" == "armbian" ]]; then
        updates="apt update -y"
        installs="apt install -y"
    elif [[ "$release" == "alpine" ]]; then
        updates="apk update"
        installs="apk add --no-cache"
    elif [[ "$release" == "almalinux" || "$release" == "rocky" || "$release" == "ol" || "$release" == "centos" ]]; then
        updates="yum update -y"
        installs="yum install -y"
    elif [[ "$release" == "fedora" || "$release" == "amzn" || "$release" == "rhel" ]]; then
        updates="dnf update -y"
        installs="dnf install -y"
    elif [[ "$release" == "arch" || "$release" == "manjaro" || "$release" == "parch" ]]; then
        updates="pacman -Sy"
        installs="pacman -S --noconfirm"
    elif [[ "$release" == "opensuse" || "$release" == "opensuse-leap" || "$release" == "opensuse-tumbleweed" ]]; then
        updates="zypper refresh"
        installs="zypper install -y"
    fi
}

install_base(){
    check_pmc
    local DEPS=() apps=("curl" "tar" "openssl" "util-linux")
    cmds=("curl" "tar" "openssl" "flock")

    for i in "${!cmds[@]}"; do
        if ! command -v "${cmds[i]}" &>/dev/null; then
            DEPS+=("${apps[i]}")
        fi
    done
    
    if [ ${#DEPS[@]} -gt 0 ]; then
        echo -e "${Tip} 安装依赖列表：${Green}${DEPS[*]}${Plain} 请稍后..."
        $updates
        $installs "${DEPS[@]}"
        echo -e "${Success} 依赖安装完成！${Plain}"
    else
        echo -e "${Success} 所有依赖已存在，不需要额外安装。${Plain}"
    fi
}

app_dir=/usr/local/s-ui
unit=/etc/systemd/system/s-ui.service
manager=/usr/bin/s-ui
repo=bryet/s-ui

fail(){
    echo -e "${Error} $*" >&2
    exit 1
}

# The download and all checks run while the previous version is still up.
download_release(){
    check_arch
    local archive="s-ui-linux-${arch}.tar.gz" url checksum
    if [[ -z "$version" ]]; then
        version=$(curl -fsSL --max-time 30 "https://api.github.com/repos/$repo/releases/latest" |
            sed -nE 's/.*"tag_name":[[:space:]]*"([^"]+)".*/\1/p')
    fi
    [[ "$version" =~ ^[[:alnum:]][[:alnum:]_.+-]*$ ]] || fail "无法获取有效的发布版本"
    url="https://github.com/$repo/releases/download/$version"
    echo -e "${Info} 正在下载并校验 S-UI $version ..."
    curl -fsSL --retry 2 --max-time 60 "$url/SHA256SUMS" -o "$stage/SHA256SUMS"
    checksum=$(awk -v name="$archive" '$2 == name || $2 == "*" name { print $1 }' "$stage/SHA256SUMS")
    [[ "$checksum" =~ ^[[:xdigit:]]{64}$ ]] || fail "缺少唯一有效的 $archive 校验值"
    curl -fsSL --retry 2 --max-time 600 "$url/$archive" -o "$stage/$archive"
    (
        cd "$stage"
        printf '%s  %s\n' "$checksum" "$archive" | sha256sum -c -
        tar -xzf "$archive" --strip-components=1 s-ui/sui s-ui/s-ui.sh s-ui/s-ui.service
    )
}

check_release_files(){
    local file actual
    for file in sui s-ui.sh s-ui.service; do
        [[ -f "$stage/$file" && -s "$stage/$file" && ! -L "$stage/$file" ]] || fail "发布包文件无效：$file"
    done
    bash -n "$stage/s-ui.sh"
    chmod 755 "$stage/sui"
    actual=$(timeout 30 "$stage/sui" -v | awk '$1=="S-UI" && $2=="Panel" && NF==3 {print $3}')
    [[ -n "$actual" && "$actual" == "${version#v}" ]] || fail "程序版本与发布版本不一致"
}

configure_new_install(){
    local custom config_port config_username config_password
    local init_dir="$stage/db" db=$1
    read -rp "是否自定义面板设置？(y/N，默认自动生成端口和密码): " custom || custom=n
    if [[ "$custom" == [yY] ]]; then
        read -rp "面板端口 (10000-65535，留空自动生成): " config_port || fail "未读到面板端口"
        read -rp "用户名 (留空自动生成): " config_username || fail "未读到用户名"
        IFS= read -rsp "密码 (留空自动生成): " config_password || fail "未读到密码"
        echo
        config_username=${config_username:-$(openssl rand -hex 4)}
    else
        config_username=admin
    fi
    config_port=${config_port:-$(shuf -i 10000-65535 -n 1)}
    [[ "$config_port" =~ ^[1-9][0-9]{4}$ && "$config_port" -le 65535 ]] || fail "面板端口无效"
    config_password=${config_password:-$(openssl rand -hex 12)}
    [[ -n "$config_username" && -n "$config_password" ]] || fail "生成初始配置失败"

    # Older releases can exit zero after reporting a failed write.
    local result
    result=$(SUI_DB_FOLDER="$init_dir" "$stage/sui" admin -username "$config_username" -password "$config_password")
    grep -qx 'reset admin credentials success' <<<"$result" || fail "设置管理员失败"
    printf '用户名: %s\n密码: %s\n' "$config_username" "$config_password"
    result=$(SUI_DB_FOLDER="$init_dir" "$stage/sui" setting -port "$config_port" -path app -subPort 2094 -subPath sub)
    local field
    for field in port path 'sub port' 'sub path'; do
        grep -qx "set $field success" <<<"$result" || fail "设置 $field 失败"
    done
    mkdir -p -m 700 -- "${db%/*}"
    [[ -s "$init_dir/s-ui.db" && ! -e "$db" && ! -e "$db-wal" && ! -e "$db-journal" ]] || fail "无法安全写入初始数据库"
    # Copy sidecars first. Publish the main database last.
    local suffix
    for suffix in -wal -shm -journal ''; do
        if [[ -f "$init_dir/s-ui.db$suffix" ]]; then
            replace_file "$init_dir/s-ui.db$suffix" "$db$suffix" 600
        fi
    done
    printf '面板端口: %s，路径: /app/，订阅端口: 2094\n' "$config_port"
    echo -e "${Warning} 请保存凭据，在受信任的网络中访问面板并配置 HTTPS。"
}

# Replace one file through a rename on its own filesystem.
replace_file(){
    local tmp
    tmp=$(mktemp "$2.new.XXXXXXXX")
    if ! install -m "$3" "$1" "$tmp" || ! mv -fT "$tmp" "$2"; then
        rm -f -- "$tmp"
        fail "替换 $2 失败"
    fi
}

backup_before_upgrade(){
    local file db=$1 pending
    mkdir -p "$app_dir/backup"
    pending=$(mktemp -d "$app_dir/backup/.partial-XXXXXXXX")
    mkdir "$pending/db"
    for file in "$app_dir/sui" "$app_dir/s-ui.sh" "$app_dir/s-ui.service"; do
        if [[ -f "$file" ]]; then cp -p -- "$file" "$pending/"; fi
    done
    if [[ -f "$manager" ]]; then cp -p -- "$manager" "$pending/manager"; fi
    if [[ -f "$unit" ]]; then cp -p -- "$unit" "$pending/unit"; fi
    # The service is stopped. Include uncheckpointed WAL pages and rollback journals.
    for file in "$db" "$db-wal" "$db-shm" "$db-journal"; do
        if [[ -f "$file" ]]; then cp -p -- "$file" "$pending/db/"; fi
    done
    [[ -s "$pending/db/s-ui.db" ]] || fail "数据库未备份，已中止升级"
    mv -T -- "$pending" "$app_dir/backup/upgrade-${pending##*-}"
    backup="$app_dir/backup/upgrade-${pending##*-}"
    echo -e "${Info} 更新前的程序和数据库已保存至 $backup"
}

cleanup(){
    local status=$?
    if (( status != 0 )); then
        echo -e "${Error} 安装或升级失败，阶段：$phase" >&2
        if [[ "$restart_old" == yes ]]; then
            systemctl start s-ui || echo -e "${Error} 旧服务未能重新启动" >&2
        elif [[ -n "$backup" ]]; then
            echo -e "${Warning} 请核查服务日志和备份 $backup，未自动覆盖数据库。" >&2
        fi
    fi
    rm -rf -- "$stage"
}

apply_release(){
    local db="${SUI_DB_FOLDER:-$app_dir/db}/s-ui.db" new_install=no
    phase=检查发布包
    [[ "$db" != *$'\n'* && "$db" != *$'\r'* ]] || fail "无效的数据库目录"
    check_release_files
    # Both the command-line installer and the transient unit acquire this lock.
    exec 9<"$app_dir"
    flock -n 9 || fail "已有安装或升级正在执行"
    if [[ -f "$db" ]]; then
        phase=停止服务
        if systemctl is-active --quiet s-ui; then
            systemctl stop s-ui
            restart_old=yes
        elif [[ -f "$unit" || "$panel_upgrade" == yes ]]; then
            systemctl stop s-ui
        fi
        phase=备份
        backup_before_upgrade "$db"
    elif [[ "$panel_upgrade" == yes || -f "$unit" || -f "$app_dir/sui" ]]; then
        fail "未找到已有安装的数据库 $db，请检查 SUI_DB_FOLDER"
    else
        new_install=yes
    fi

    if [[ "$new_install" == yes ]]; then
        phase=初始设置
        configure_new_install "$db"
    fi
    phase=替换程序
    mv -fT "$stage/sui" "$app_dir/sui"
    # After migration begins a previous binary may no longer understand the DB.
    restart_old=no
    if [[ "$new_install" == no ]]; then
        phase=迁移数据库
        "$app_dir/sui" migrate
    fi
    phase=安装服务
    replace_file "$stage/s-ui.sh" "$app_dir/s-ui.sh" 755
    replace_file "$stage/s-ui.service" "$app_dir/s-ui.service" 644
    replace_file "$stage/s-ui.sh" "$manager" 755
    # Keep the operator's environment, working directory and other unit edits.
    if [[ ! -f "$unit" ]]; then
        if [[ -n "$SUI_DB_FOLDER" ]]; then
            # Quote the custom folder in the new unit so the service uses
            # the same database as the initial configuration and healthcheck.
            local folder=${SUI_DB_FOLDER//\\/\\\\}
            folder=${folder//\"/\\\"}
            folder=${folder//%/%%}
            printf '\n[Service]\nEnvironment="SUI_DB_FOLDER=%s"\n' "$folder" >> "$stage/s-ui.service"
        fi
        replace_file "$stage/s-ui.service" "$unit" 644
    fi
    systemctl daemon-reload
    phase=启动服务
    if [[ "$panel_upgrade" == yes ]]; then
        systemctl start s-ui
    else
        systemctl enable s-ui --now
    fi
    phase=健康检查
    for ((i=0; i<30; i++)); do
        if systemctl is-active --quiet s-ui && "$app_dir/sui" healthcheck >/dev/null 2>&1; then
            echo -e "${Success} s-ui $version 面板已启动并通过监听检查。"
            if [[ "$panel_upgrade" == no ]]; then
                echo -e "${Tip} 查看面板访问地址：$app_dir/sui uri"
            fi
            return 0
        fi
        sleep 1
    done
    fail "面板未通过健康检查，请查看 journalctl -u s-ui"
}

main(){
    set -eo pipefail
    # Keep cleanup state alive after main returns and the EXIT trap runs.
    version=${1:-} stage="" backup="" phase=准备 restart_old=no panel_upgrade=no
    if [[ "$version" == --apply-upgrade ]]; then
        # Only a directory created next to the running binary by upgrade.go.
        stage=$(dirname -- "${BASH_SOURCE[0]}")
        [[ "${stage%/*}" == "$app_dir" && "${stage##*/}" =~ ^\.update-[0-9]+$ ]] || fail "无效的升级目录"
        panel_upgrade=yes
        version=${2:-}
        trap cleanup EXIT
        sleep 2
    else
        install_base
        mkdir -p "$app_dir"
        stage=$(mktemp -d "$app_dir/.install-XXXXXXXX")
        trap cleanup EXIT
        phase=下载与校验
        download_release
    fi
    cd "$app_dir"
    apply_release
}

main "$@"
