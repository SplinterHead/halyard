package manager

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"os"

	"github.com/gorilla/websocket"
	"github.com/docker/docker/api/types"
	"github.com/SplinterHead/halyard/api"
	"github.com/SplinterHead/halyard/internal/pkg/agentclient"
	"github.com/SplinterHead/halyard/internal/pkg/docker"
)

type ContainerAggregator struct {
	docker   *docker.Client
	client   *http.Client
	agentDir *AgentDirectory
}

func NewContainerAggregator(cli *docker.Client, agentDir *AgentDirectory) *ContainerAggregator {
	token := os.Getenv("HALYARD_AGENT_TOKEN")
	return &ContainerAggregator{
		docker:   cli,
		client:   agentclient.NewClient(token),
		agentDir: agentDir,
	}
}

func (m *ContainerAggregator) ListAllContainers(ctx context.Context) ([]api.ContainerInfo, error) {
	// Get nodes to know hostnames
	nodes, err := m.docker.NodeList(ctx, types.NodeListOptions{})
	if err != nil {
		return nil, err
	}
	nodeMap := make(map[string]string)
	for _, n := range nodes {
		nodeMap[n.ID] = n.Description.Hostname
	}

	// Get active agents from directory
	activeAgents := m.agentDir.GetAllAgents()

	mutator := func(item *api.ContainerInfo, nodeID string) {
		item.Node = nodeMap[nodeID]
	}
	allContainers := GatherFromAgents[api.ContainerInfo](m.client, "/containers", activeAgents, mutator)
	return allContainers, nil
}
func (m *ContainerAggregator) GetContainerDetail(ctx context.Context, id, nodeName string) (api.ContainerDetail, error) {
	agentIP, err := m.getAgentIP(ctx, nodeName)
	if err != nil {
		return api.ContainerDetail{}, err
	}

	// 2. Fetch from agent
	resp, err := m.client.Get(fmt.Sprintf("https://%s:9090/containers/detail?id=%s", agentIP, id))
	if err != nil {
		return api.ContainerDetail{}, err
	}
	defer resp.Body.Close()

	if err := agentclient.ParseError(resp, http.StatusOK); err != nil {
		return api.ContainerDetail{}, err
	}

	var detail api.ContainerDetail
	if err := json.NewDecoder(resp.Body).Decode(&detail); err != nil {
		return api.ContainerDetail{}, err
	}

	detail.Node = nodeName
	detail.Secrets = m.resolveContainerSecrets(ctx, detail.Labels)
	return detail, nil
}

// resolveContainerSecrets resolves Swarm secret references for a container from
// its originating Swarm task (or service spec fallback) on the manager node.
func (m *ContainerAggregator) resolveContainerSecrets(ctx context.Context, labels map[string]string) []api.SecretRef {
	if taskID := labels["com.docker.swarm.task.id"]; taskID != "" {
		if task, _, err := m.docker.TaskInspectWithRaw(ctx, taskID); err == nil && task.Spec.ContainerSpec != nil {
			if len(task.Spec.ContainerSpec.Secrets) > 0 {
				return extractSecretRefs(task.Spec.ContainerSpec.Secrets)
			}
		}
	}
	if serviceID := labels["com.docker.swarm.service.id"]; serviceID != "" {
		if svc, _, err := m.docker.ServiceInspectWithRaw(ctx, serviceID, types.ServiceInspectOptions{InsertDefaults: true}); err == nil {
			if svc.Spec.TaskTemplate.ContainerSpec != nil {
				return extractSecretRefs(svc.Spec.TaskTemplate.ContainerSpec.Secrets)
			}
		}
	}
	return make([]api.SecretRef, 0)
}

func (m *ContainerAggregator) getAgentIP(ctx context.Context, nodeName string) (string, error) {
	ip, ok := m.agentDir.GetAgentIPByHostname(nodeName)
	if !ok {
		return "", fmt.Errorf("agent not found on node %s in AgentDirectory", nodeName)
	}
	return ip, nil
}
func (m *ContainerAggregator) StreamLogsWS(ctx context.Context, id, nodeName string, w http.ResponseWriter, r *http.Request) error {
	agentIP, err := m.getAgentIP(ctx, nodeName)
	if err != nil {
		return err
	}

	// 1. Upgrade client connection
	var upgrader = websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool { return true },
	}
	clientConn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return err
	}
	defer clientConn.Close()

	// 2. Connect to agent WS
	agentURL := fmt.Sprintf("wss://%s:9090/containers/logs?id=%s", agentIP, id)
	headers := http.Header{}
	if token := os.Getenv("HALYARD_AGENT_TOKEN"); token != "" {
		headers.Add("Authorization", "Bearer "+token)
	}
	dialer := &websocket.Dialer{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
	agentConn, _, err := dialer.Dial(agentURL, headers)
	if err != nil {
		clientConn.WriteMessage(websocket.TextMessage, []byte("Error connecting to agent: "+err.Error()))
		return err
	}
	defer agentConn.Close()

	// 3. Proxy loop
	errChan := make(chan error, 2)
	
	// Agent -> Client
	go func() {
		for {
			mt, message, err := agentConn.ReadMessage()
			if err != nil {
				errChan <- err
				return
			}
			if err := clientConn.WriteMessage(mt, message); err != nil {
				errChan <- err
				return
			}
		}
	}()

	// Client -> Agent (for close messages etc)
	go func() {
		for {
			mt, message, err := clientConn.ReadMessage()
			if err != nil {
				errChan <- err
				return
			}
			if err := agentConn.WriteMessage(mt, message); err != nil {
				errChan <- err
				return
			}
		}
	}()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-errChan:
		return err
	}
}

func (m *ContainerAggregator) StartContainer(ctx context.Context, id, nodeName string) error {
	agentIP, err := m.getAgentIP(ctx, nodeName)
	if err != nil {
		return err
	}
	resp, err := m.client.Post(fmt.Sprintf("https://%s:9090/containers/start?id=%s", agentIP, id), "application/json", nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return agentclient.ParseError(resp, http.StatusNoContent, http.StatusOK)
}

func (m *ContainerAggregator) StopContainer(ctx context.Context, id, nodeName string) error {
	agentIP, err := m.getAgentIP(ctx, nodeName)
	if err != nil {
		return err
	}
	resp, err := m.client.Post(fmt.Sprintf("https://%s:9090/containers/stop?id=%s", agentIP, id), "application/json", nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return agentclient.ParseError(resp, http.StatusNoContent, http.StatusOK)
}

func (m *ContainerAggregator) RestartContainer(ctx context.Context, id, nodeName string) error {
	agentIP, err := m.getAgentIP(ctx, nodeName)
	if err != nil {
		return err
	}
	resp, err := m.client.Post(fmt.Sprintf("https://%s:9090/containers/restart?id=%s", agentIP, id), "application/json", nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return agentclient.ParseError(resp, http.StatusNoContent, http.StatusOK)
}

func (m *ContainerAggregator) DeleteContainer(ctx context.Context, id, nodeName string, force bool) error {
	agentIP, err := m.getAgentIP(ctx, nodeName)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, fmt.Sprintf("https://%s:9090/containers/remove?id=%s&force=%t", agentIP, id, force), nil)
	if err != nil {
		return err
	}
	resp, err := m.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return agentclient.ParseError(resp, http.StatusNoContent, http.StatusOK)
}

func (m *ContainerAggregator) ProxyExecWS(ctx context.Context, id, nodeName, shell string, w http.ResponseWriter, r *http.Request) error {
	agentIP, err := m.getAgentIP(ctx, nodeName)
	if err != nil {
		return err
	}

	var upgrader = websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool { return true },
	}
	clientConn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return err
	}
	defer clientConn.Close()

	agentURL := fmt.Sprintf("wss://%s:9090/containers/exec?id=%s&shell=%s", agentIP, id, shell)
	headers := http.Header{}
	if token := os.Getenv("HALYARD_AGENT_TOKEN"); token != "" {
		headers.Add("Authorization", "Bearer "+token)
	}
	dialer := &websocket.Dialer{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
	agentConn, _, err := dialer.Dial(agentURL, headers)
	if err != nil {
		clientConn.WriteMessage(websocket.TextMessage, []byte("\r\nError connecting to agent: "+err.Error()+"\r\n"))
		return err
	}
	defer agentConn.Close()

	errChan := make(chan error, 2)
	
	// Agent -> Client
	go func() {
		for {
			mt, message, err := agentConn.ReadMessage()
			if err != nil {
				errChan <- err
				return
			}
			if err := clientConn.WriteMessage(mt, message); err != nil {
				errChan <- err
				return
			}
		}
	}()

	// Client -> Agent
	go func() {
		for {
			mt, message, err := clientConn.ReadMessage()
			if err != nil {
				errChan <- err
				return
			}
			if err := agentConn.WriteMessage(mt, message); err != nil {
				errChan <- err
				return
			}
		}
	}()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-errChan:
		return err
	}
}

