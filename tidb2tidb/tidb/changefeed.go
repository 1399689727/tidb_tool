package tidb

import (
	"fmt"
	"github.com/sirupsen/logrus"
	"os"
	"os/exec"
	"strings"
)

type ChangeFeed struct {
	*S3
	*Backup
	*Restore
	SPdHost      string
	CtlVersion   string
	CDCStatement string
}

func writeFile(fname string, content string) error {

	f, err := os.OpenFile(fname, os.O_WRONLY|os.O_TRUNC|os.O_CREATE, 0777)
	if err != nil {
		fmt.Println("file create failed. err: " + err.Error())
	} else {
		// offset
		//os.Truncate(filename, 0) //clear
		n, _ := f.Seek(0, os.SEEK_END)
		_, err = f.WriteAt([]byte(content), n)
		logrus.Info(fmt.Sprintf("write %s succeed!", fname))
		defer f.Close()
	}
	return nil
}

func (cf *ChangeFeed) Run() (err error) {

	var db_tag string
	cdc_changefeed := "./cdc_changefeed.toml"
	// 生成配置文件：cdc_changefeed.toml
	content := fmt.Sprintf("\n# 指定配置文件中涉及的库名、表名是否为大小写敏感\n# 该配置会同时影响 filter 和 sink 相关配置，默认为 true\ncase-sensitive = true\n\n# 是否输出 old value，从 v4.0.5 开始支持，从 v5.0 开始默认为 true\nenable-old-value = true\n\n[filter]\n# 忽略指定 start_ts 的事务\n#ignore-txn-start-ts = [1, 2]\n\n# 过滤器规则\n# 过滤规则语法：https://docs.pingcap.com/zh/tidb/stable/table-filter#表库过滤语法\nrules = ['%s.*']\n\n[mounter]\n# mounter 线程数，用于解码 TiKV 输出的数据\nworker-num = 16\n\n[sink]\n# 对于 MQ 类的 Sink，可以通过 dispatchers 配置 event 分发器\n# 支持 default、ts、rowid、table 四种分发器，分发规则如下：\n# - default：有多个唯一索引（包括主键）时按照 table 模式分发；只有一个唯一索引（或主键）按照 rowid 模式分发；如果开启了 old value 特性，按照 table 分发\n# - ts：以行变更的 commitTs 做 Hash 计算并进行 event 分发\n# - rowid：以所选的 HandleKey 列名和列值做 Hash 计算并进行 event 分发\n# - table：以表的 schema 名和 table 名做 Hash 计算并进行 event 分发\n# matcher 的匹配语法和过滤器规则语法相同\ndispatchers = [\n    {matcher = ['%s.*'], dispatcher = \"table\"},\n]\n# 对于 MQ 类的 Sink，可以指定消息的协议格式\n# 目前支持 default、canal、avro 和 maxwell 四种协议。default 为 TiCDC Open Protocol\n#protocol = \"canal-json\"\n\n[cyclic-replication]\n# 是否开启环形同步\nenable = false\n# 当前 TiCDC 的复制 ID\n#replica-id = 3\n#filter-replica-ids = [4]\n# 需要过滤掉的同步 ID\n#filter-replica-ids = [2,3]\n# 是否同步 DDL\nsync-ddl = true",
		cf.Restore.BackupDB, cf.Restore.BackupDB)
	err = writeFile(cdc_changefeed, content)
	if err != nil {
		logrus.Error(err)
		return
	}

	// 生成创建ticdc task任务
	task_tag := strings.ReplaceAll(strings.ReplaceAll(cf.Restore.DHost, ".", "-"), ":", "-")
	logrus.Info(cf.Restore.BackupDB)
	if cf.Restore.BackupDB == "*" {
		db_tag = "full"
	} else {
		db_tag = strings.ReplaceAll(cf.Restore.BackupDB, "_", "-")
	}
	task_name := fmt.Sprintf("%s-%s", db_tag, task_tag)
	logrus.Info(task_name)

	cf.CDCStatement = fmt.Sprintf("tiup %s cdc changefeed --pd=http://%s --sink-uri=mysql://<user>:<password>@%s --changefeed-id=%s --start-ts=%d --config %s create",
		cf.CtlVersion,
		cf.SPdHost,
		cf.Restore.HostUser,
		cf.Restore.HostPwd,
		cf.Restore.DHost,
		task_name,
		cf.Backup.BackResult.BackupTS,
		cdc_changefeed,
	)

	logrus.Info(cf.CDCStatement)
	cmd := exec.Command("bash", "-c", cf.CDCStatement)
	out, err := cmd.CombinedOutput()
	// 输出命令执行结果
	if err != nil {
		fmt.Println(string(out))
		logrus.Error(err.Error())
		return
	}
	logrus.Info(string(out))
	return
}
