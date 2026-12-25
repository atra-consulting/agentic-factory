package cli

// The `agent` and `proxy` commands, as factory/cli.py.

import (
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/agent"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/proxy"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
)

func (j *job) agent() (int, error) {
	raw, code, err := j.start()
	if code != 0 || err != nil {
		return code, err
	}
	return 0, agent.Run(agent.Job{Repo: j.repo, Workdir: j.workdir, Env: j.env,
		Log: func(line string) { fmt.Fprintln(j.stderr, "factory agent: "+line) }}, raw)
}

// proxy needs no repo and no env allowlist: it runs in a stock container. It
// reads one variable.
func (j *job) proxy(listen string) (int, error) {
	token := j.env["FACTORY_MODEL_TOKEN"]
	if token == "" || token == proxy.Placeholder {
		return 0, crash("FACTORY_MODEL_TOKEN must hold the real model token")
	}
	colon := strings.LastIndexByte(listen, ':')
	host, port := "", ""
	if colon >= 0 {
		host, port = listen[:colon], listen[colon+1:]
	}
	number, err := strconv.Atoi(port)
	if host == "" || err != nil || number < 0 || strings.Trim(port, "0123456789") != "" {
		return 0, crash("--listen " + pycompat.Repr(listen) + " is not host:port")
	}
	fmt.Fprintf(j.stderr, "factory proxy: listening on %s:%d\n", host, number)
	listener, err := net.Listen("tcp4", net.JoinHostPort(host, strconv.Itoa(number)))
	if err != nil {
		return 0, crash("cannot listen: " + err.Error())
	}
	upstream := j.options.ModelUpstream
	if upstream == "" {
		upstream = proxy.Upstream
	}
	server := &http.Server{Handler: proxy.New(token, upstream, func(line string) {
		fmt.Fprintln(j.stderr, "factory proxy: "+line)
	}), DisableGeneralOptionsHandler: true}
	return 0, server.Serve(listener)
}
