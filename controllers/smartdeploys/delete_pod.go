package smartdeploys

import (
	"context"
	"errors"
	"math/rand"

	corev1 "k8s.io/api/core/v1"
)

// 过滤非terminating的pod
func filterAvailPods(pods []corev1.Pod) []corev1.Pod {
	avail := []corev1.Pod{}
	for _, pod := range pods {
		if pod.DeletionTimestamp == nil {
			avail = append(avail, pod)
		}
	}
	return avail
}

// 删除一个pod
func deleteOnePod(r *SmartdeployReconciler, availPods []corev1.Pod, ctx context.Context) error {
	if len(availPods) == 0 {
		return errors.New("没有可删除的pod")
	}

	s := rand.Intn(len(availPods))
	// 选第 1 个 Pod 删除，也可以随机
	pod := &availPods[s]

	return r.Delete(ctx, pod)
}
