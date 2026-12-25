# CodeForge

**Sistema multiagente para construção, revisão e validação de código utilizando Go e modelos de linguagem locais.**

## Sobre o projeto

CodeForge é um projeto experimental desenvolvido em Go com o objetivo de explorar a arquitetura de sistemas multiagentes aplicados à engenharia de software.

A proposta é criar um fluxo automatizado no qual diferentes agentes de inteligência artificial trabalham em conjunto para transformar requisitos em implementações de código.

Cada agente possui uma responsabilidade específica, enquanto um Orchestrator desenvolvido em Go controla a execução do processo.

O projeto utiliza modelos locais através do Ollama, permitindo executar os experimentos sem depender de uma API externa de inteligência artificial.

## Objetivos

- Estudar arquitetura multiagente.
- Trabalhar com interfaces e injeção de dependências em Go.
- Implementar comunicação com modelos de linguagem.
- Desenvolver fluxos automatizados de construção de código.
- Criar mecanismos de revisão e correção incremental.
- Implementar validação automatizada de código.
- Explorar execução segura de ferramentas externas.
- Desenvolver um sistema extensível e modular.

## Arquitetura

O CodeForge utiliza uma arquitetura baseada em agentes especializados e um orquestrador central.

### Fluxo de execução

```text
             USER REQUEST
                   |
                   v
              ORCHESTRATOR
                   |
                   v
                PLANNER
                   |
                   v
               DEVELOPER
                   |
                   v
               REVIEWER
                   |
             +-----+-----+
             |           |
          APPROVED    REJECTED
             |           |
             v           v
          FINISHED    DEVELOPER
                         |
                         v
                      REVIEWER
                         |
                    MAX ATTEMPTS
                         |
                         v
                  HUMAN REVIEW
```

O fluxo de correção possui um limite de três tentativas de implementação.

### Agentes

| Agente | Responsabilidade |
|---|---|
| Planner | Analisa os requisitos e cria o plano de implementação. |
| Developer | Gera e corrige os arquivos do projeto. |
| Reviewer | Analisa a implementação e identifica problemas. |

### Orchestrator

O Orchestrator é responsável por:

- Inicializar e coordenar os agentes.
- Controlar a ordem de execução.
- Compartilhar o contexto entre os agentes.
- Controlar o limite de tentativas.
- Encaminhar revisões ao Developer.
- Registrar o histórico das tentativas.
- Comparar arquivos entre versões.
- Determinar o resultado do workflow.

A lógica de orquestração é implementada em Go tradicional, sem depender de um modelo de linguagem.

## Tecnologias

- **Go:** linguagem principal.
- **Ollama:** execução local dos modelos de linguagem.
- **Qwen 2.5 Coder 3B:** modelo utilizado nos primeiros experimentos.
- **HTTP:** comunicação com a API do Ollama.
- **JSON:** comunicação estruturada entre os agentes.

## Estrutura do projeto

```text
codeforge/
│
├── cmd/
│   └── codeforge/
│       └── main.go
│
├── internal/
│   ├── agent/
│   │   ├── agent.go
│   │   ├── planner.go
│   │   ├── developer.go
│   │   └── reviewer.go
│   │
│   ├── domain/
│   │   ├── task.go
│   │   └── workflow.go
│   │
│   ├── llm/
│   │   ├── client.go
│   │   └── ollama.go
│   │
│   └── orchestrator/
│       └── orchestrator.go
│
├── prompts/
│
├── configs/
│
├── go.mod
│
└── README.md
```

A estrutura poderá evoluir conforme novas funcionalidades forem implementadas.

## Requisitos

- Go instalado.
- Ollama instalado.
- Modelo de linguagem compatível com geração de código.
- Memória e capacidade de processamento suficientes para executar o modelo escolhido.

## Instalação

### 1. Instale o Ollama

Acesse:

https://ollama.com/download

### 2. Baixe o modelo

```powershell
ollama pull qwen2.5-coder:3b
```

### 3. Verifique o modelo

```powershell
ollama list
```

### 4. Clone o projeto

```powershell
git clone https://github.com/marcosx3/codeforge.git
cd codeforge
```

### 5. Execute o projeto

```powershell
go mod tidy
go run ./cmd/codeforge
```

O projeto utiliza por padrão o modelo `qwen2.5-coder:3b`.

Para utilizar outro modelo disponível no Ollama:

```powershell
$env:OLLAMA_MODEL = "nome-do-modelo"
go run ./cmd/codeforge
```

## Funcionalidades implementadas

- [x] Estrutura inicial do projeto.
- [x] Modelagem de tarefas e workflows.
- [x] Interfaces para agentes.
- [x] Cliente HTTP para Ollama.
- [x] Agente Planner.
- [x] Agente Developer.
- [x] Agente Reviewer.
- [x] Orchestrator central.
- [x] Ciclo automático de revisão e correção.
- [x] Limite de três tentativas.
- [x] Compartilhamento de arquivos anteriores.
- [x] Compartilhamento do feedback do Reviewer.
- [x] Histórico das tentativas em memória.
- [x] Comparação de arquivos entre versões.

## Próximas funcionalidades

- [ ] Testes unitários do Orchestrator.
- [ ] Medição do tempo de execução dos agentes.
- [ ] Contabilização de tokens utilizados.
- [ ] Testes reais de compilação e execução do código gerado.
- [ ] Agente Tester.
- [ ] Agente Security.
- [ ] Workspace isolado para geração de arquivos.
- [ ] Execução controlada de comandos.
- [ ] Integração com Git.
- [ ] Persistência de workflows utilizando SQLite.
- [ ] API HTTP.
- [ ] Interface para acompanhamento dos workflows.
- [ ] Sistema de aprovação humana.

## Segurança

CodeForge ainda está em desenvolvimento experimental.

Os agentes de inteligência artificial não devem ser considerados autoridades definitivas sobre a qualidade ou segurança do código.

A aprovação do Reviewer representa uma avaliação feita pelo modelo, não uma garantia de que o código compila, funciona ou está livre de vulnerabilidades.

A execução de código gerado deverá ocorrer futuramente em um ambiente isolado, com permissões controladas e aprovação humana quando necessário.

## Filosofia do projeto

A inteligência artificial é responsável por analisar, planejar, implementar e revisar.

O código Go é responsável por coordenar, controlar, validar e impor limites ao processo.

O objetivo não é simplesmente criar vários agentes conversando entre si, mas construir um sistema de engenharia de software automatizado, modular, observável e seguro.

## Status

**Em desenvolvimento.**

Projeto educacional e experimental voltado ao estudo de Go, inteligência artificial local e arquitetura multiagente.
