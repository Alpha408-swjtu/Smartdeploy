/*
Copyright 2025.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package smartdeploys

import (
	"context"
	"time"

	smartdeploysv1 "github.com/Alpha408-swjtu/Smartdeploy/apis/smartdeploys/v1"

	"github.com/google/uuid"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/source"
)

// SmartdeployReconciler reconciles a Smartdeploy object
type SmartdeployReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

//+kubebuilder:rbac:groups=smartdeploys.upgrade.com,resources=smartdeploys,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups=smartdeploys.upgrade.com,resources=smartdeploys/status,verbs=get;update;patch
//+kubebuilder:rbac:groups=smartdeploys.upgrade.com,resources=smartdeploys/finalizers,verbs=update

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the cluster closer to the desired state.
// TODO(user): Modify the Reconcile function to compare the state specified by
// the Smartdeploy object against the actual cluster state, and then
// perform operations to make the cluster state reflect the state specified by
// the user.
//
// For more details, check Reconcile and its Result here:
// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.10.0/pkg/reconcile
func (r *SmartdeployReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	//获取sd实例
	smartDeploy := &smartdeploysv1.Smartdeploy{}
	if err := r.Get(ctx, req.NamespacedName, smartDeploy); err != nil {
		if errors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		logger.Error(err, "获取smartdeploy实例失败")
		return ctrl.Result{}, err
	}

	//定义label选择器关联pod
	labelSelector := labels.SelectorFromSet(map[string]string{"app": smartDeploy.Name})
	podList := &corev1.PodList{}
	if err := r.List(ctx, podList, client.InNamespace(req.Namespace), client.MatchingLabelsSelector{Selector: labelSelector}); err != nil {
		logger.Error(err, "获取关联pod失败")
		return ctrl.Result{}, err
	}
 
	// 精确删除
	for _, pod := range podList.Items {
		if val, ok := pod.Annotations["smartdeploy/delete"]; ok && val == "true" {
			logger.Info("发现标记删除的pod,将删除", "pod", pod.Name)

			// 删除 Pod
			if err := r.Delete(ctx, &pod); err != nil {
				logger.Error(err, "删除标记的pod失败")
				return ctrl.Result{Requeue: true, RequeueAfter: 1 * time.Second}, err
			}

			// 清理 annotation 防止重复触发
			if pod.Annotations != nil {
				patch := client.MergeFrom(pod.DeepCopy())
				delete(pod.Annotations, "smartdeploy/delete")
				if err := r.Patch(ctx, &pod, patch); err != nil {
					logger.Error(err, "清理pod annotation失败")
				}
			}

			// 安全减副本，保证不会小于 1
			if smartDeploy.Spec.Replicas > 1 {
				retryErr := retry.RetryOnConflict(retry.DefaultRetry, func() error {
					latest := &smartdeploysv1.Smartdeploy{}
					if err := r.Get(ctx, client.ObjectKeyFromObject(smartDeploy), latest); err != nil {
						return err
					}
					latest.Spec.Replicas--
					return r.Update(ctx, latest)
				})
				if retryErr != nil {
					logger.Error(retryErr, "更新smartdeploy副本数失败")
					return ctrl.Result{Requeue: true, RequeueAfter: 2 * time.Second}, retryErr
				}
			}

			// 更新 Status（可选，但推荐）
			retryErr := retry.RetryOnConflict(retry.DefaultRetry, func() error {
				latest := &smartdeploysv1.Smartdeploy{}
				if err := r.Get(ctx, client.ObjectKeyFromObject(smartDeploy), latest); err != nil {
					return err
				}

				// 统计最新就绪 pod
				availPods := filterAvailPods(podList.Items)
				latest.Status.CurrentReplicas = int32(len(availPods))
				latest.Status.ReadyReplicas = 0
				for _, p := range podList.Items {
					if p.Status.Phase == corev1.PodRunning {
						for _, cond := range p.Status.Conditions {
							if cond.Type == corev1.PodReady && cond.Status == corev1.ConditionTrue {
								latest.Status.ReadyReplicas++
								break
							}
						}
					}
				}

				latest.Status.DesiredReplicas = latest.Spec.Replicas
				return r.Status().Update(ctx, latest)
			}) 
			if retryErr != nil {
				logger.Error(retryErr, "更新smartdeploy状态失败")
			}

			logger.Info("已精确删除一个pod,自动缩容 -1")
			return ctrl.Result{Requeue: true}, nil
		}
	}

	//统计pod状态,就绪pod
	availPods := filterAvailPods(podList.Items)
	desiredReplicas := smartDeploy.Spec.Replicas
	currentReplicas := int32(len(availPods))
	readyReplicas := int32(0)

	for _, pod := range podList.Items {
		if pod.Status.Phase == corev1.PodRunning {
			for _, cond := range pod.Status.Conditions {
				if cond.Type == corev1.PodReady && cond.Status == corev1.ConditionTrue {
					readyReplicas++
					break
				}
			}
		}
	}

	smartDeploy.Status.DesiredReplicas = desiredReplicas

	//调整pod的数量
	if currentReplicas < desiredReplicas { //创建pod
		createCount := desiredReplicas - currentReplicas
		for i := int32(0); i < createCount; i++ {
			podName := smartDeploy.Name + "-" + uuid.New().String()[0:8]
			podLabels := map[string]string{}
			podAnnotations := map[string]string{}

			if len(smartDeploy.Spec.Template.Labels) > 0 {
				for k, v := range smartDeploy.Spec.Template.Labels {
					podLabels[k] = v
				}
			}

			if len(smartDeploy.Spec.Template.Annotations) > 0 {
				for k, v := range smartDeploy.Spec.Template.Annotations {
					podAnnotations[k] = v
				}
			}

			if _, exsist := podLabels["app"]; !exsist {
				podLabels["app"] = smartDeploy.Name
			}

			pod := &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Name:        podName,
					Namespace:   smartDeploy.Namespace,
					Labels:      podLabels,
					Annotations: podAnnotations,
				},
				Spec: smartDeploy.Spec.Template.Spec,
			}

			if err := ctrl.SetControllerReference(smartDeploy, pod, r.Scheme); err != nil {
				logger.Error(err, "pod关联controller失败")
				return ctrl.Result{}, err
			}

			if err := r.Create(ctx, pod); err != nil {
				logger.Error(err, "创建pod失败")
				return ctrl.Result{Requeue: true, RequeueAfter: 2 * time.Second}, err
			}

			logger.Info("创建pod成功", "pod", podName)
		}
		return ctrl.Result{Requeue: true, RequeueAfter: 500 * time.Millisecond}, nil
	} else if currentReplicas > desiredReplicas { //删除pod
		if err := deleteOnePod(r, availPods, ctx); err != nil {
			logger.Error(err, "删除pod失败")
			return ctrl.Result{Requeue: true, RequeueAfter: 1 * time.Second}, err
		}

		//更新kubectl get smartdeploy时status的显示
		smartDeploy.Status.DesiredReplicas = desiredReplicas
		smartDeploy.Status.CurrentReplicas = currentReplicas
		smartDeploy.Status.ReadyReplicas = readyReplicas

		if err := r.Status().Update(ctx, smartDeploy); err != nil {
			return ctrl.Result{Requeue: true, RequeueAfter: 1 * time.Second}, err
		}

		logger.Info("缩容：删除了 1 个 pod")
		//reconcile回滚，下次再删下一个，直到调谐到期望状态
		return ctrl.Result{Requeue: true, RequeueAfter: 500 * time.Millisecond}, nil
	}

	// 重新统计最新Pod状态（操作后刷新）
	latestPodList := &corev1.PodList{}
	if err := r.List(ctx, latestPodList,
		client.InNamespace(req.Namespace),
		client.MatchingLabelsSelector{Selector: labelSelector}); err != nil {
		logger.Error(err, "获取pod最终状态失败")
		return ctrl.Result{}, err
	}

	// 重新计算状态
	latestCurrent := int32(len(latestPodList.Items))
	latestReady := int32(0)
	for _, pod := range latestPodList.Items {
		if pod.Status.Phase == corev1.PodRunning {
			for _, cond := range pod.Status.Conditions {
				if cond.Type == corev1.PodReady && cond.Status == corev1.ConditionTrue {
					latestReady++
					break
				}
			}
		}
	}

	// 更新Status
	smartDeploy.Status.CurrentReplicas = latestCurrent
	smartDeploy.Status.ReadyReplicas = latestReady
	if err := r.Status().Update(ctx, smartDeploy); err != nil {
		logger.Error(err, "更新smartdeploy状态失败")
		return ctrl.Result{Requeue: true, RequeueAfter: 2 * time.Second}, err
	}

	// 若未达到期望状态，定期重试同步
	if latestReady != desiredReplicas {
		return ctrl.Result{Requeue: true, RequeueAfter: 3 * time.Second}, nil
	}

	return ctrl.Result{}, nil
}

// 事件过滤器，更新、查找、删除
func (r *SmartdeployReconciler) SetupWithManager(mgr ctrl.Manager) error {
	// 只针对 Smartdeploy 对象打印日志
	sdPredicates := predicate.Funcs{
		CreateFunc: func(e event.CreateEvent) bool {
			log.FromContext(context.Background()).Info("Smartdeploy 创建事件",
				"name", e.Object.GetName(), "namespace", e.Object.GetNamespace())
			return true
		},
		UpdateFunc: func(e event.UpdateEvent) bool {
			log.FromContext(context.Background()).Info("Smartdeploy 更新事件",
				"name", e.ObjectNew.GetName(), "namespace", e.ObjectNew.GetNamespace())
			return true
		},
		DeleteFunc: func(e event.DeleteEvent) bool {
			log.FromContext(context.Background()).Info("Smartdeploy 删除事件",
				"name", e.Object.GetName(), "namespace", e.Object.GetNamespace())
			return true
		},
	}

	// Pod 只对注解变化触发日志
	podPredicate := predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldVal := e.ObjectOld.GetAnnotations()["smartdeploy/delete"]
			newVal := e.ObjectNew.GetAnnotations()["smartdeploy/delete"]
			if oldVal != "true" && newVal == "true" {
				log.FromContext(context.Background()).Info("Pod smartdeploy/delete 注解更新为 true",
					"name", e.ObjectNew.GetName(), "namespace", e.ObjectNew.GetNamespace())
				return true
			}
			return false
		},
	}

	return ctrl.NewControllerManagedBy(mgr).
		For(&smartdeploysv1.Smartdeploy{}, builder.WithPredicates(sdPredicates)). // 只监听 Smartdeploy
		Watches(&source.Kind{Type: &corev1.Pod{}},
			&handler.EnqueueRequestForOwner{
				OwnerType:    &smartdeploysv1.Smartdeploy{},
				IsController: true,
			},
			builder.WithPredicates(podPredicate), // Pod 只对注解变化处理
		).
		Complete(r)
}

