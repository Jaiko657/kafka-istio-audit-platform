# ─── Istio Gateway, DestinationRules, AuthorizationPolicies ───────────────────
# Gateway in istio-system so Helm VirtualService (istio-system/audit-gateway) works.
# DestinationRules add circuit breaker (outlier detection) and connection limits.
# AuthorizationPolicies restrict who can call query-api, audit-summary, and ingestor.

resource "kubernetes_manifest" "istio_gateway" {
  manifest = {
    apiVersion = "networking.istio.io/v1beta1"
    kind       = "Gateway"
    metadata = {
      name      = "audit-gateway"
      namespace = kubernetes_namespace.istio_system.metadata[0].name
    }
    spec = {
      selector = {
        istio = "ingressgateway"
      }
      servers = [
        {
          port = {
            number   = 80
            name     = "http"
            protocol = "HTTP"
          }
          hosts = ["*"]
        }
      ]
    }
  }

  depends_on = [helm_release.istiod, helm_release.istio_ingress]
}

# ─── DestinationRules (audit namespace) ────────────────────────────────────────

resource "kubernetes_manifest" "destination_rule_query_api" {
  manifest = {
    apiVersion = "networking.istio.io/v1beta1"
    kind       = "DestinationRule"
    metadata = {
      name      = "query-api"
      namespace = kubernetes_namespace.audit.metadata[0].name
    }
    spec = {
      host = "query-api"
      trafficPolicy = {
        outlierDetection = {
          consecutive5xx             = 5
          consecutiveGatewayErrors   = 5
          interval                   = "30s"
          baseEjectionTime           = "30s"
          maxEjectionPercent         = 50
        }
        connectionPool = {
          http = {
            h2MaxRequests                 = 100
            http1MaxRequestsPerConnection  = 1
          }
          tcp = {
            maxConnections = 100
          }
        }
      }
      subsets = [
        { name = "v1", labels = { version = "v1" } },
        { name = "v2", labels = { version = "v2" } }
      ]
    }
  }

  depends_on = [helm_release.istiod, kubernetes_namespace.audit]
}

resource "kubernetes_manifest" "destination_rule_ingestor" {
  manifest = {
    apiVersion = "networking.istio.io/v1beta1"
    kind       = "DestinationRule"
    metadata = {
      name      = "ingestor"
      namespace = kubernetes_namespace.audit.metadata[0].name
    }
    spec = {
      host = "ingestor"
      trafficPolicy = {
        outlierDetection = {
          consecutive5xx             = 5
          consecutiveGatewayErrors   = 5
          interval                   = "30s"
          baseEjectionTime           = "30s"
          maxEjectionPercent         = 50
        }
        connectionPool = {
          tcp  = { maxConnections = 100 }
          http = { h2MaxRequests  = 100 }
        }
      }
      subsets = [
        { name = "v1", labels = { version = "v1" } }
      ]
    }
  }

  depends_on = [helm_release.istiod, kubernetes_namespace.audit]
}

# ─── AuthorizationPolicies (audit namespace) ────────────────────────────────

resource "kubernetes_manifest" "authz_query_api" {
  manifest = {
    apiVersion = "security.istio.io/v1beta1"
    kind       = "AuthorizationPolicy"
    metadata = {
      name      = "allow-query-api-callers"
      namespace = kubernetes_namespace.audit.metadata[0].name
    }
    spec = {
      selector = {
        matchLabels = { app = "query-api" }
      }
      action = "ALLOW"
      rules = [
        { from = [{ source = { namespaces = ["istio-system"] } }] },
        {
          from = [{
            source = {
              namespaces   = [kubernetes_namespace.audit.metadata[0].name]
              sourceLabels = { app = "audit-summary" }
            }
          }]
        }
      ]
    }
  }

  depends_on = [helm_release.istiod, kubernetes_namespace.audit]
}

resource "kubernetes_manifest" "authz_audit_summary" {
  manifest = {
    apiVersion = "security.istio.io/v1beta1"
    kind       = "AuthorizationPolicy"
    metadata = {
      name      = "allow-audit-summary-callers"
      namespace = kubernetes_namespace.audit.metadata[0].name
    }
    spec = {
      selector = {
        matchLabels = { app = "audit-summary" }
      }
      action = "ALLOW"
      rules = [
        { from = [{ source = { namespaces = ["istio-system"] } }] }
      ]
    }
  }

  depends_on = [helm_release.istiod, kubernetes_namespace.audit]
}

resource "kubernetes_manifest" "authz_ingestor" {
  manifest = {
    apiVersion = "security.istio.io/v1beta1"
    kind       = "AuthorizationPolicy"
    metadata = {
      name      = "allow-ingestor-callers"
      namespace = kubernetes_namespace.audit.metadata[0].name
    }
    spec = {
      selector = {
        matchLabels = { app = "ingestor" }
      }
      action = "ALLOW"
      rules = [
        {
          from = [{
            source = {
              namespaces   = [kubernetes_namespace.audit.metadata[0].name]
              sourceLabels = { app = "producer" }
            }
          }]
        }
      ]
    }
  }

  depends_on = [helm_release.istiod, kubernetes_namespace.audit]
}
