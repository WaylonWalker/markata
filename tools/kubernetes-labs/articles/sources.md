# Sample application source record

These upstream projects are candidates for article fixtures. Revisions are
immutable commit IDs, not floating branch names. The checked-in topology file
is a small, static, sanitized excerpt and is not a deployment bundle.

| Project | Pinned revision | License | Use and suitability |
| --- | --- | --- | --- |
| [GoogleCloudPlatform/microservices-demo (Online Boutique)](https://github.com/GoogleCloudPlatform/microservices-demo) | tag `v0.10.7`, commit `5b608cb1dfe317d05e4f1bb8c99b7618452fde87`; [release manifest](https://github.com/GoogleCloudPlatform/microservices-demo/blob/5b608cb1dfe317d05e4f1bb8c99b7618452fde87/release/kubernetes-manifests.yaml) | Apache-2.0 ([license](https://github.com/GoogleCloudPlatform/microservices-demo/blob/5b608cb1dfe317d05e4f1bb8c99b7618452fde87/LICENSE)) | Chosen for the static map: its release manifest has clear frontend and product-catalog Deployments and Services, stable names/labels, and a declared frontend-to-catalog address. The versioned release is a deterministic source snapshot. Its gRPC-heavy real app is outside the current lab adapter's supported behavior, so the fixture teaches topology only and must not be presented as running in Webernetes. |
| [kubernetes/examples — Guestbook](https://github.com/kubernetes/examples/tree/22934a040acbb0c0aa103023ccbd871507bf17f6/web/guestbook) | commit `22934a040acbb0c0aa103023ccbd871507bf17f6`; [all-in-one manifest](https://github.com/kubernetes/examples/blob/22934a040acbb0c0aa103023ccbd871507bf17f6/web/guestbook/all-in-one/guestbook-all-in-one.yaml) | Apache-2.0 ([license](https://github.com/kubernetes/examples/blob/22934a040acbb0c0aa103023ccbd871507bf17f6/LICENSE)) | Strong teaching reference: a compact web/Redis topology makes Services, selectors, and replicas easy to explain. Its Redis and application behavior are not available in the current adapter, so use it as a static source or prose reference, not as a claimed interactive fixture. |
| [microservices-demo/microservices-demo (Sock Shop)](https://github.com/microservices-demo/microservices-demo) | tag `0.0.12`, commit `a0aafea82a478f98d61d71bd5c66cd379bf3d048` | Apache-2.0 ([license](https://github.com/microservices-demo/microservices-demo/blob/a0aafea82a478f98d61d71bd5c66cd379bf3d048/LICENSE)) | Considered for service-to-service comparisons, but not selected: the repository is archived, and its larger service graph and storage dependencies are a poor fit for the current engine boundary. Prefer maintained, versioned Online Boutique snapshots for static topology. |

## Sanitization and attribution

`fixtures/online-boutique-topology.yaml` derives from
`release/kubernetes-manifests.yaml` at the Online Boutique revision above. It
keeps only the `frontend` and `productcatalogservice` Deployment/Service
relationships. It removes environment, identity, probes, annotations, and
cluster-specific configuration. Container image references are replaced with
`example.invalid` placeholders. The resources are structurally valid and a
cluster could accept them, but the placeholders will fail to pull and omitted
configuration means the sample cannot run as shipped. The file must never be
applied to a cluster.

The manifest source identifies Google LLC copyright and Apache License 2.0.
The upstream LICENSE is included at
[`licenses/GoogleCloudPlatform-microservices-demo-LICENSE.txt`](licenses/GoogleCloudPlatform-microservices-demo-LICENSE.txt).
No upstream `NOTICE` file exists at the pinned revision. The sample is only a
candidate reference; before distributing a runtime bundle, review all upstream
LICENSE and NOTICE obligations for every dependency and asset. This draft does
not copy application code or container images.

## Verification performed

- Confirmed Online Boutique tag `v0.10.7` resolves to the listed commit and
  reviewed its release manifest and LICENSE at that tag.
- Confirmed the Guestbook source path and LICENSE at the pinned Kubernetes
  examples commit.
- Confirmed Sock Shop is archived and inspected its tagged source and LICENSE.
- The current runtime package remains uninstalled/unverified per
  `../README.md`; none of these upstream apps are claimed to run in it.
