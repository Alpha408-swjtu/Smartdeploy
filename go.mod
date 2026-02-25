module github.com/Alpha408-swjtu/Smartdeploy

go 1.16

require (
	github.com/google/uuid v1.1.2
	github.com/onsi/ginkgo v1.16.5
	github.com/onsi/gomega v1.17.0
	// 升级到支持gRPC探针的版本（1.23+）
	k8s.io/api v0.23.0
	k8s.io/apimachinery v0.23.0
	k8s.io/client-go v0.23.0
	sigs.k8s.io/controller-runtime v0.11.0 // 适配1.23版本的controller-runtime
)
