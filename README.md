# SDK Go da Assinafy

*Português · [Read in English](README.en.md)*

[![CI](https://github.com/assinafy/golang-sdk/actions/workflows/ci.yml/badge.svg)](https://github.com/assinafy/golang-sdk/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/assinafy/golang-sdk/v2.svg)](https://pkg.go.dev/github.com/assinafy/golang-sdk/v2)

Cliente Go, só com a biblioteca padrão, para as 171 operações de integração da [API Assinafy v1](https://api.assinafy.com.br/v1/docs),
autenticado por chave de API ou OAuth. Crie as credenciais no aplicativo.
Requer Go 1.26+ e TLS 1.2+. Métodos, campos de requisição, respostas, autenticação e
erros estão em [docs/API.md](docs/API.md).

## Instalação e cliente

```bash
go get github.com/assinafy/golang-sdk/v2
```

`NewClient` aceita `APIKey`, `Token` ou `TokenSource`, nessa ordem de precedência.
`AccountID` é a conta padrão e `Timeout` vale 30 segundos quando não informado.
Use `SandboxBaseURL` no ambiente de testes. URLs externas precisam
ser HTTPS; HTTP é aceito somente em loopback para testes locais.

```go
client, err := assinafy.NewClient(assinafy.ClientOptions{
	APIKey: os.Getenv("ASSINAFY_API_KEY"), AccountID: os.Getenv("ASSINAFY_ACCOUNT_ID"),
	BaseURL: assinafy.SandboxBaseURL,
	AcceptLanguage: "pt-BR",
})
```

O cliente é seguro para uso concorrente. Métodos recebem `context.Context`,
desembrulham `{status,message,data}`, devolvem `*errors.APIError` para respostas de
falha, `*errors.NetworkError` para transporte e erros que envolvem
`errors.ErrInvalidInput` para rejeições locais.

## Programa completo: PDF até documento certificado

Defina `ASSINAFY_API_KEY`, `ASSINAFY_ACCOUNT_ID`, `ASSINAFY_PDF_PATH`,
`ASSINAFY_SIGNER_NAME` e `ASSINAFY_SIGNER_EMAIL`, então execute `go run main.go`.
O exemplo usa o ambiente de teste, envia uma notificação real e espera a assinatura por até
30 minutos. O e-mail precisa ser entregável (400 `InvalidEmail` caso contrário).

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	assinafy "github.com/assinafy/golang-sdk/v2"
	"github.com/assinafy/golang-sdk/v2/models"
)

func must[T any](value T, err error) T {
	if err != nil { log.Fatal(err) }
	return value
}

func findOrCreateSigner(ctx context.Context, client *assinafy.Client, email string) *models.Signer {
	for page := 1; ; page++ {
		result := must(client.Signers.List(ctx, "", &models.ListParams{Search: email, Page: page}))
		for i := range result.Data {
			signer := &result.Data[i]
			if signer.Email != nil && strings.EqualFold(*signer.Email, email) {
				return signer
			}
		}
		if page >= result.Pagination.PageCount { break }
	}
	return must(client.Signers.Create(ctx, "", &models.CreateSignerRequest{
		FullName: os.Getenv("ASSINAFY_SIGNER_NAME"), Email: &email,
	}))
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	client := must(assinafy.NewClient(assinafy.ClientOptions{
		APIKey: os.Getenv("ASSINAFY_API_KEY"), AccountID: os.Getenv("ASSINAFY_ACCOUNT_ID"),
		BaseURL: assinafy.SandboxBaseURL,
	}))
	pdf := must(os.ReadFile(os.Getenv("ASSINAFY_PDF_PATH")))
	document := must(client.Documents.Upload(ctx, "", pdf, "document.pdf", nil))
	fmt.Printf("document=%s\n", document.ID)

	signer := findOrCreateSigner(ctx, client, os.Getenv("ASSINAFY_SIGNER_EMAIL"))
	fmt.Printf("signer=%s\n", signer.ID)
	estimate := must(client.Assignments.EstimateCostWithRequest(ctx, document.ID,
		&models.EstimateAssignmentCostRequest{
			Method: models.MethodVirtual,
			Signers: []models.EstimateAssignmentCostSigner{{
				ID: signer.ID, VerificationMethod: models.VerificationMethodEmail,
			}},
		}))
	if !estimate.HasSufficientResources {
		if estimate.Message != nil { log.Fatal(*estimate.Message) }
		log.Fatal("Insufficient resources")
	}

	assignment := must(client.Assignments.Create(ctx, document.ID,
		&models.CreateAssignmentRequest{
			Method: models.MethodVirtual, MaxTotalCredits: &estimate.TotalCredits,
			IdempotencyKey: "sign-" + document.ID,
			Signers: []models.SignerReference{{
				ID: signer.ID, VerificationMethod: models.VerificationMethodEmail,
				NotificationMethods: []string{models.NotificationMethodEmail},
			}},
		}))
	fmt.Printf("assignment=%s\n", assignment.ID)

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		document = must(client.Documents.Get(ctx, document.ID))
		switch document.Status {
		case models.StatusCertificated:
			pdf = must(client.Documents.Download(ctx, document.ID, "certificated"))
			out := must(os.CreateTemp(".", "document-*-signed.pdf"))
			_, writeErr := out.Write(pdf)
			closeErr := out.Close()
			if writeErr != nil { log.Fatal(writeErr) }
			if closeErr != nil { log.Fatal(closeErr) }
			fmt.Printf("pdf=%s\n", out.Name())
			return
		case models.StatusExpired, models.StatusRejectedBySigner,
			models.StatusRejectedByUser, models.StatusFailed:
			log.Fatalf("signing ended with status %q", document.Status)
		}
		select {
		case <-ctx.Done(): log.Fatal(ctx.Err())
		case <-ticker.C:
		}
	}
}
```

Guarde cada ID assim que o receber. Se perder a resposta de `Assignments.Create`,
use o mesmo documento e a mesma `IdempotencyKey` para recuperar a solicitação sem
novo convite ou cobrança. Com OAuth, peça `documents:write` e `documents:read`.
Sem a chave, consulte o documento antes de tentar de novo. Repetir o upload cria outro documento.

Reutilize um signatário existente porque o e-mail é único na conta. Assignments `collect`
exigem `metadata_ready`, IDs de página e campos com coordenadas de 150 DPI.
O método padrão é `virtual`. Para `collect`, confira `HasSignature` e `HasInitial` em
`Signers.GetSelf`. As duas imagens são obrigatórias, mesmo sem campo de rubrica.
Envie os arquivos que faltam com `Signers.UploadSignatureWithReuse` e os tipos
`"signature"` e `"initial"`. Após a confirmação do signatário, preencha `Value`
com o tipo de cada campo de imagem. O documento mantém as imagens usadas na assinatura.

Para um campo `choice`, informe de 2 a 20 opções, como
`Choices: &[]string{"Mensal", "Anual"}`. Use `Display: models.NullableValue("radio")`
para exibir os botões. Em `SignDocumentItem.Value`, envie o texto exato da opção.
Para marcar um `checkbox`, use `JSONValue: new(json.RawMessage("true"))` com
`encoding/json`. Valide com `Fields.Validate` e o código do signatário.
[Campos e valores](docs/API.md#choice-and-checkbox-fields).

Consulte o uso de etiquetas com `client.Tags.WithExpand("in_use,documents_count").List(ctx, "", "")`.
Para baixar o PDF PAdES com o token do link de conclusão, use
`client.SignerDocuments.DownloadByToken(ctx, token, true)`.

## Verificação, notificação e assinatura

- `Email`: notificação e OTP por e-mail.
- `Whatsapp`: notificação e OTP por WhatsApp; exige o recurso no plano (403 `PlanRestricted`).
- `IdDocumentFaceMatchBasic`: captura biométrica hospedada, CPF válido, consentimento
  explícito e revisão pela conta quando o resultado fica `InReview`.
- `DigitalCertificate`: ICP-Brasil A1/A3 via Web PKI, CPF ou CNPJ correspondente, assignment
  virtual e signatário sozinho no passo; estime o preço do plano antes de criar.

Links de `Assignment.SigningURLs` permitem pedir o convite por e-mail; WhatsApp e
signatários embedded podem retornar URL nula (string vazia no SDK). Uma experiência própria
usa `GetSigningInfo`, `GetSelf`, `VerifyOTP`, `ConfirmData`,
`AcceptTermsOnly`, `UploadSignatureWithReuse` e `Assignments.Sign`, sempre com o
`signer-access-code`. Biometria usa `GetIdentityVerification` e
`StartIdentityVerification`. Certificados usam `StartCertificateSignature` e
`CompleteCertificateSignature`; os dois payloads ainda não fazem parte da descrição
OpenAPI publicada. `Documents.GetAsSigner`, `DownloadAsSigner`, `ThumbnailAsSigner` e
`DownloadPageAsSigner` dão acesso às representações permitidas ao signatário. O SDK
nunca mistura o código do signatário com credenciais da conta.

Use `RequireSignatureImage: true` na solicitação, no envelope ou na criação por
modelo para exigir a imagem da assinatura virtual. A regra vale para envios agendados.
Uma imagem já salva é suficiente. Em caso de `SignatureMissing`, peça ao signatário
a imagem e envie-a com `Signers.UploadSignatureWithReuse`. Certificados dispensam a imagem.

Para exigir a rolagem até o fim, defina `RequireScrollToEnd: true` na solicitação
de assinatura. Na página própria, use `GetSigningInfoWithParams` com
`Expand: "require_scroll_to_end"`. Só depois de o signatário chegar ao fim, envie
`models.SignOptions{ScrolledToEnd: true}` em `Assignments.SignWithOptions`.
[Assinatura em lote e com certificado](docs/API.md#scroll-requirement).

Nos planos pagos, `HideSigners: true` oculta os signatários uns dos outros e
`HideSignerCount: true` oculta também a quantidade. [Regras](docs/API.md#hidden-signers).
Em `collect`, `FieldName` e `FieldRequired` ajustam o nome e a obrigatoriedade do campo só naquele documento.

Para assinar em duas qualidades, repita o mesmo ID com valores distintos de
`SignAs` na estimativa e na criação. Em `collect`, indique a qualidade em cada
campo desse signatário. [Regras de cobrança](docs/API.md#one-contact-in-two-capacities).

Em planos compatíveis, use `models.ReminderDaily` ou `models.ReminderWeekly` em `Reminder` para
lembretes automáticos por e-mail. O signatário pode interrompê-los com
`Signers.StopReminders`; lembretes manuais e avisos de prazo continuam ativos.

Use `Documents.Search` com `Expand: "awaiting_certification"` para identificar
documentos assinados por todos que aguardam certificação. Em `SignerDocuments.List`,
se `IsReadable` for falso, oriente o signatário a abrir o link do próprio documento.
`PlanLimitNear` e `PlanLimitReached` controlam os avisos de consumo por e-mail
em `Users.UpdateNotificationPreferences`.

Use `models.NotificationPreferenceSignerEmailFailed` nas preferências de e-mail do
usuário e na política da conta para avisar sobre falhas na entrega de convites.
Acompanhe cada assinatura com `signer_signed_document`. Em solicitações com
verificação por e-mail, o signatário pode assinar pela conta Assinafy com e-mail
confirmado, sem digitar o código nem gerar o evento `signer_email_verified`.

Para consultar uma página de documentos resumidos, use `SignerDocuments.Search` com
o código do signatário ou `SearchPageAsWorkspace` com as credenciais da conta.
[Filtros e paginação](docs/API.md#document-filters-and-pagination).

## Aprovação e troca de signatário

Nos planos pagos, inclua `Approvers: []models.AssignmentApprover{{ID: reviewerID}}`
na estimativa e na criação da solicitação. Use contatos distintos dos signatários.
Após o OTP, consulte `Signers.GetWorkflow`. Para o papel `approver`, aguarde a
decisão da pessoa e chame `Signers.Approve` com `models.SignOptions{}` ou
`Assignments.Decline` com o motivo. Só informe `ScrolledToEnd: true` após a leitura
até o fim. As assinaturas começam quando todos aprovam.

Com `AllowHandoff: true` na solicitação ou no envelope, ofereça `Signers.Handoff`
somente se `Handoff` vier preenchido. O signatário pode transferir uma vez para
um novo contato. O remetente pode consultar `Assignments.PreviewReplacement` e
chamar `Assignments.ReplaceSigner` com um contato existente e
`MaxTotalCredits: &preview.Credits`. Nos dois casos, confirme os documentos,
envie todos os IDs na ordem recebida e informe o motivo. Em caso de 409,
consulte e confirme a lista novamente. Veja os [campos e as regras](docs/API.md#approvals-handoffs-and-replacements).

## Envelopes e assinatura incorporada

`client.Envelopes` reúne até 20 documentos por convite, com custo estimado,
`MaxTotalCredits` e `IdempotencyKey`. Faça upload, espere `metadata_ready`, estime,
crie e acompanhe cada documento até `certificated`; baixe o ZIP do envelope.
`client.Embed` registra origens HTTPS e cria sessões de cinco minutos para iframe,
com signatário `Embedded: true` e verificação Email ou WhatsApp. OAuth não cria essas
sessões. Carregue a URL devolvida sem registrá-la; cada abertura exige nova sessão.
[Payloads e fluxos](docs/API.md#envelope-request-and-response-payloads).

Template com `IdempotencyKey` delega validação e novas tentativas à API. `ScheduledSends`
agenda envios, `Documents.SetWatchers` define observadores e `Documents.Cancel` cancela
um documento pendente sem apagá-lo; veja a [referência](docs/API.md#scheduled-sends-and-document-participants).

## Equipes, identidade e contratos

`client.Teams.List` usa `teams:read`. Proprietários gerenciam equipes e membros com
`teams:write`. Para restringir o acesso desde o upload, passe `map[string]string{"team_id": teamID}`
como metadados. Confira `SigningFeatures.Teams` e use `Documents.SetTeam`,
`Envelopes.SetTeam` ou `Templates.SetTeam` (`templates:write`). Mover um modelo
altera a equipe apenas dos documentos gerados a partir daí.
Se o proprietário enviar `nil`, todos na conta terão acesso. `Documents.DeleteIfUnassigned`
só apaga documentos sem solicitação de assinatura, inclusive em envios simultâneos.

`Accounts.GetIdentity` e `UpdateIdentity` usam a chave ou o token de usuário do
proprietário. `Accounts.Usage` informa o tipo da assinatura, recursos e saldos.
`Users.GetSelfWithAccounts` retorna o perfil e as contas com a política `RequireMFA`.
`Accounts.Update` aceita `RequireMFA: new(true)` quando o proprietário já usa MFA.
`Accounts.UploadLogoAndGet` retorna o tipo, a versão e a data da atualização.
`AcceptLanguage` seleciona o idioma das respostas. Com o código de acesso,
`Signers.SetLanguage` salva `pt-BR` ou `en` para a página de assinatura e os e-mails.

Após o upload, use `Contracts.Set` para registrar os termos e `Get` para consultá-los.
Envie `UpdatedAt` ao editar. Em caso de 409 `ContractChanged`, releia os termos.
`Related` reúne os aditivos. `Renew` e `Terminate` controlam a vigência separadamente
das assinaturas. Veja [equipes e identidade](docs/API.md#workspace-identity-and-team-payloads)
e [contratos](docs/API.md#contract-tracking-payloads).

## Retenção de documentos

O proprietário consulta o prazo com `Accounts.GetDocumentRetention` e o define com
`Accounts.SetDocumentRetention`. A regra inclui documentos já concluídos.
Consulte a data de ocultação com `Documents.GetRetention` e use `Documents.Keep`
para preservar um documento. Após a ocultação, use `Accounts.ListHiddenDocuments`
e `Accounts.RestoreHiddenDocument` antes da exclusão definitiva, prevista para
30 dias depois. Desativar a regra mantém as exclusões já agendadas para documentos
ocultos. Veja [prazos e permissões](docs/API.md#document-retention).

## OAuth de marketplace

Use `oauth.Config` com autorização por código, PKCE S256 e um `state` novo por
tentativa. Valide `state` e `iss`, troque o código imediatamente, salve o token antes
do uso e conecte o `oauth.TokenSource` ao `Client`. Refresh tokens rotacionam: salve o
novo token antes de expô-lo, serialize renovações por conexão e use uma trava no
armazenamento quando houver várias instâncias. Cada renovação reinicia o prazo de 30 dias. Reutilizar o token anterior
encerra a conexão. `oauth.ErrRefreshIndeterminate` exige
reconexão, salvo quando o armazenamento já contém um token diferente e mais recente.
Na desconexão, pare chamadas, espere a renovação, revogue o último refresh token salvo
e só então apague-o. Valide `id_token` RS256 com o JWKS do emissor; o SDK não faz isso.

Peça somente os escopos necessários. `offline_access` habilita refresh; documentos,
modelos, conta, webhooks, OpenID, perfil e e-mail têm constantes próprias. Descoberta
fica em `DiscoverProtectedResource` e `DiscoverAuthorizationServer`, validando
`resource` e `issuer` sem redirecionamentos. Endpoints externos exigem HTTPS.

Em um erro 403, `errors.InsufficientScope` pode indicar permissão ausente com nome
de escopo vazio. Confira os escopos da operação antes de reconectar.
`oauth.Config.UserInfo` exige `openid`. Consulte `oauth.ErrorCode` para identificar
`oauth.ErrCodeInsufficientScope`.

## Webhooks e operação segura

Crie o endpoint com `SigningEnabled`, persista o segredo `whsec_` devolvido uma única
vez e valide o corpo bruto com `NewWebhookVerifier(secret).VerifyRequest(headers,
body)`. Deduplique por `webhook-id`, responda `2xx` rapidamente e processe depois.
Rotação invalida o segredo anterior; `KeepPrevious: true` permite sobreposição por
24 horas. A API repete falhas transitórias e mantém sete
dias de histórico; veja os estados, tentativas e payloads em
[docs/API.md#webhook-payloads](docs/API.md#webhook-payloads).

Não repita mutações, uploads ou notificações automaticamente. Leituras podem usar
backoff quando `errors.IsRetryable` for verdadeiro. Trate URLs de assinatura,
`signer-access-code`, tokens e chaves como credenciais; nunca os registre. Downloads
voltam como `[]byte` e devem ser gravados com permissões restritas.

## Referência e desenvolvimento

- [docs/API.md](docs/API.md): 171 operações, payloads completos, paginação e binários.
- [Go Reference](https://pkg.go.dev/github.com/assinafy/golang-sdk/v2): todos os símbolos exportados.
- [SECURITY.md](SECURITY.md): comunicação privada de vulnerabilidades.
- Modelos, contratos, campos, templates, atividades e preferências estão na
  referência completa; o README mantém apenas o fluxo principal executável.

```bash
go build ./... && go vet ./... && go test -race ./...
```

Licença: [MIT](LICENSE).
