# vault Specification

## Purpose

Stores dev/pre-prod secrets locally and encrypted so that plaintext values exist only in memory, organized in four scopes of increasing specificity: global and environment-global (shared across projects), project-global, and project + environment.

## Requirements

### Requirement: Master key management

The system SHALL obtain the master key (32 bytes) by preferring the operating system keyring and, when it is unavailable, by deriving it from a user-supplied passphrase using Argon2id. The master key MUST NOT ever be stored in plaintext next to the encrypted data.

#### Scenario: Keyring available

- **WHEN** a master key exists in the operating system keyring
- **THEN** the system uses it without prompting for a passphrase

#### Scenario: Environment without a keyring

- **WHEN** the system runs in an environment without a keyring (e.g. CI or container)
- **THEN** the system prompts for a passphrase and derives the master key with Argon2id using a persisted salt

#### Scenario: Master key missing without fallback

- **WHEN** there is no key in the keyring and no passphrase is provided
- **THEN** the system fails with an error explaining how to unlock the vault, without exposing data

### Requirement: Per-value authenticated encryption

The system SHALL encrypt each sensitive secret value independently with AES-256-GCM and a random nonce per operation. A stored sensitive value SHALL always be a valid AES-256-GCM blob; a sensitive definition whose stored value cannot be a valid ciphertext is an inconsistent definition.

#### Scenario: Same value encrypted twice

- **WHEN** the same sensitive secret value is stored twice
- **THEN** the resulting ciphertexts are different

#### Scenario: Tamper detection

- **WHEN** the encrypted data of a sensitive value is modified on disk
- **THEN** decryption fails and the system reports an integrity error instead of returning an incorrect value

### Requirement: Names remain readable

Project, environment and key names MUST remain readable without decryption.

#### Scenario: Readable metadata

- **WHEN** the storage is inspected without decrypting
- **THEN** project, environment and key names are readable and sensitive values are not

### Requirement: Non-sensitive values stay cleartext

A value whose definition is non-sensitive MUST NOT be encrypted, SHALL be readable in storage, and SHALL be marked as non-sensitive; a sensitive value MUST NOT be readable in storage. A non-sensitive effective definition MUST NOT be passed to decryption.

#### Scenario: Configuration value readable at rest

- **WHEN** the storage is inspected without decrypting
- **THEN** a non-sensitive configuration value is readable

#### Scenario: Non-sensitive value is never decrypted

- **WHEN** the effective definition of a key is non-sensitive
- **THEN** the system returns its stored cleartext without attempting decryption

### Requirement: Master-key mismatch classification

When the vault has at least one sensitive definition and none of its sensitive values decrypts with the provided master key, the system SHALL report a master-key mismatch and explain the likely causes: a different passphrase or keyring, or a vault written by another installation or version.

#### Scenario: Master key does not match the vault

- **WHEN** the vault has at least one sensitive definition and no sensitive value decrypts with the provided master key
- **THEN** the system reports a master-key mismatch describing the likely causes, instead of a per-key integrity error

### Requirement: Specific unreadable definition classification

When only some sensitive definitions fail, the system SHALL report the specific unreadable definition. A definition marked sensitive whose stored value is shorter than the AES-GCM nonce plus tag length SHALL be reported as an inconsistent definition rather than as a tampered value.

#### Scenario: A single definition is unreadable

- **WHEN** some sensitive definitions decrypt and one does not
- **THEN** the system reports that specific definition as unreadable, distinct from a master-key mismatch

#### Scenario: Structurally impossible ciphertext

- **WHEN** a definition is marked sensitive but its stored value is shorter than the nonce plus tag length
- **THEN** the system reports an inconsistent definition, distinct from a tampered value

### Requirement: Vaults without sensitive definitions resolve

When the vault has no sensitive definitions, resolution SHALL succeed for any master key.

#### Scenario: No sensitive definitions

- **WHEN** the vault has no sensitive definitions
- **THEN** resolution succeeds regardless of the master key

### Requirement: Failure errors carry no values

Errors that report an unreadable vault or an unreadable definition MUST NOT contain a secret value.

#### Scenario: Failure errors carry no values

- **WHEN** the system reports an unreadable vault or an unreadable definition
- **THEN** the error contains no secret value

### Requirement: Unlock verifies the master key

When a vault that contains at least one sensitive definition is unlocked for use, the system SHALL verify that the provided master key can read the vault before serving any value, and SHALL fail with a master-key mismatch when no sensitive definition can be decrypted with it.

#### Scenario: Wrong master key fails at unlock

- **WHEN** a vault containing sensitive definitions is unlocked with a master key that decrypts none of them
- **THEN** unlocking fails with a master-key mismatch before any value is served

### Requirement: Verification stops at the first decryption

The verification SHALL stop at the first sensitive definition that decrypts, so a matching key costs a single decryption.

#### Scenario: Matching key stops at the first success

- **WHEN** the master key decrypts the first sensitive definition checked
- **THEN** verification stops without reading further definitions

### Requirement: Vaults without sensitive definitions unlock without verification

A vault with no sensitive definitions SHALL unlock without verification.

#### Scenario: Vault without sensitive definitions unlocks without a key check

- **WHEN** a vault containing no sensitive definitions is unlocked
- **THEN** it unlocks successfully without attempting decryption

### Requirement: Partially unreadable vaults still unlock

When at least one sensitive definition decrypts, the vault SHALL unlock even if some other definitions cannot be read; those are reported per definition when resolved.

#### Scenario: Partially unreadable vault still unlocks

- **WHEN** a vault is unlocked with a key that decrypts at least one but not all sensitive definitions
- **THEN** the vault unlocks and the unreadable definitions are reported individually when resolved

### Requirement: Global and per-environment secret model

The system SHALL allow global secrets (applying to every environment of a project) and per-environment secrets within the same project. When resolving the effective value of a key, the environment value SHALL take precedence over the global value.

#### Scenario: Global applies to all environments

- **WHEN** a key exists only as a project global
- **THEN** its value resolves in any environment of that project

#### Scenario: Environment overrides global

- **WHEN** a key exists both as a global and in a specific environment
- **THEN** the value resolved for that environment is the environment value

#### Scenario: Fallback to global

- **WHEN** a key exists as a global and does not exist in the queried environment
- **THEN** the resolved value is the global value

### Requirement: Shared secret scopes

The system SHALL allow secrets to be defined outside any single project, in two shared scopes: an environment-global scope that applies to the named environment across every project, and a global scope that applies to every project and every environment. The system SHALL derive the set of shared environments from the names of existing project environments and from names already carrying an environment-global secret.

#### Scenario: Environment-global applies across projects

- **WHEN** a key is defined in the environment-global scope for environment "staging"
- **THEN** its value resolves for the "staging" environment of every project that has a "staging" environment

#### Scenario: Environment-global does not leak to other environment names

- **WHEN** a key is defined in the environment-global scope for environment "staging"
- **THEN** it does not resolve for a project environment named "prod"

#### Scenario: Global applies everywhere

- **WHEN** a key is defined in the global scope
- **THEN** its value resolves for every project and every environment

#### Scenario: Shared environment is offered before any project defines it

- **WHEN** an environment-global secret exists for a name no project currently uses
- **THEN** the system still treats that name as a shared environment

### Requirement: Effective resolution across scopes

The system SHALL resolve the effective value of a key by choosing the most specific scope in which the key is defined, in the order: project + environment, then project-global, then environment-global, then global. When the project-global and environment-global scopes both define the key, the project-global value SHALL win.

#### Scenario: Project and environment beats every other scope

- **WHEN** a key is defined in the project + environment scope and in one or more broader scopes
- **THEN** the value resolved for that project and environment is the project + environment value

#### Scenario: Project-global beats environment-global

- **WHEN** a key is defined both in the project-global scope and in the environment-global scope for the queried environment
- **THEN** the value resolved is the project-global value

#### Scenario: Environment-global beats global

- **WHEN** a key is defined both in the environment-global scope for the queried environment and in the global scope
- **THEN** the value resolved is the environment-global value

#### Scenario: Fallback through every tier

- **WHEN** a key is defined only in the global scope
- **THEN** its value resolves for every project and environment that does not define it more specifically

#### Scenario: Source scope can be determined

- **WHEN** the system resolves a key for a project and environment
- **THEN** it can report which of the four scopes supplied the winning value

### Requirement: Shared scope management

The system SHALL allow creating, updating and deleting secrets in the environment-global and global scopes, and SHALL allow the same key to be defined independently in each of the four scopes without collision.

#### Scenario: Same key in all scopes

- **WHEN** the same key is defined as global, environment-global, project-global and project + environment
- **THEN** all four definitions are stored and the precedence rule selects the effective value

#### Scenario: Delete a shared secret

- **WHEN** a secret is deleted from the global scope
- **THEN** keys of that name defined in more specific scopes remain and resolution falls back to them

#### Scenario: Duplicate within a shared scope

- **WHEN** a key is created twice in the same shared scope for the same environment name
- **THEN** the system updates the existing definition instead of creating a duplicate

### Requirement: Identifiers and uniqueness

The system SHALL identify each project by a unique name (slug). It SHALL allow the same key to exist simultaneously in each of the four scopes (global, environment-global, project-global and project + environment), but MUST NOT allow duplicates within the same scope. Environment sharing SHALL be matched by the environment name exactly.

#### Scenario: Duplicate project

- **WHEN** creation of a project with an existing slug is attempted
- **THEN** the system rejects the creation

#### Scenario: Duplicate key in the same scope

- **WHEN** creation of a key that already exists in the same project and scope is attempted
- **THEN** the system updates the existing value rather than creating a duplicate

#### Scenario: Global and environment with the same key

- **WHEN** a key is defined as project-global and another with the same name is defined in an environment of the same project
- **THEN** the system accepts both and applies the precedence rule

#### Scenario: Shared scope duplicate resolution

- **WHEN** a key is defined twice in the environment-global scope for the same environment name
- **THEN** the system stores a single definition and rejects the duplicate as a conflict

### Requirement: Weak secret warning

The system SHALL warn the user when a secret value is too short to be reliably redacted, without necessarily preventing storage.

#### Scenario: Short value

- **WHEN** the user stores a secret whose length is below the redaction threshold
- **THEN** the system shows a warning that the value will not be redacted from command output

### Requirement: Portable passphrase-protected backup

The system SHALL allow exporting the vault to a file encrypted with a user-chosen passphrase and importing it on another machine, independently of the availability of the source keyring.

#### Scenario: Export and import on another machine

- **WHEN** the vault is exported with a passphrase and imported on another machine using that passphrase
- **THEN** projects, environments, project-scoped secrets and shared secrets become available with their original values

#### Scenario: Wrong passphrase on import

- **WHEN** a backup is imported with an incorrect passphrase
- **THEN** the system rejects the import and does not modify the existing vault

### Requirement: Backup covers all scopes

The backup SHALL include secrets from all four scopes, and import SHALL accept backups produced before the shared scopes existed.

#### Scenario: Shared secrets survive a round trip

- **WHEN** a vault containing environment-global and global secrets is exported and imported
- **THEN** those shared secrets are restored with their scopes intact

#### Scenario: Import of a pre-shared-scopes backup

- **WHEN** a backup created before shared scopes existed is imported
- **THEN** its project and environment secrets are restored into the corresponding project + environment and project-global scopes

### Requirement: Backup preserves metadata

The backup SHALL preserve each definition's type, hint and sensitivity, and SHALL accept backups produced before key metadata existed, importing their definitions as sensitive with no type and no hint.

#### Scenario: Metadata survives a round trip

- **WHEN** a vault containing typed, hinted and non-sensitive definitions is exported and imported
- **THEN** every definition is restored with its type, hint and sensitivity intact

#### Scenario: Import of a pre-metadata backup

- **WHEN** a backup created before key metadata existed is imported
- **THEN** its definitions are imported as sensitive with no type and no hint

### Requirement: Multi-process concurrency

The system SHALL support several processes (multiple MCP servers and the UI) reading and writing the same storage concurrently without corrupting it, including simultaneous access to shared scopes.

#### Scenario: Concurrent writes

- **WHEN** the UI writes a shared secret while an MCP server reads another project
- **THEN** both operations complete without corruption or unhandled lock errors

### Requirement: Metadata fields and defaults

Each secret definition MAY carry a type drawn from `url`, `host`, `connection-string`, `token`, `password`, `text`; a free-form hint describing how to use the value; and a sensitivity flag. When no metadata is supplied, a definition SHALL default to type `text`, sensitivity `true`, and an empty hint.

#### Scenario: Defaults when no metadata is supplied

- **WHEN** a value is stored without a type and without a sensitivity flag
- **THEN** the definition is type `text`, sensitive, with no hint

### Requirement: Metadata describes the value without containing it

The type and hint MUST describe the value and MUST NOT contain the value itself.

#### Scenario: Hint must not contain the value

- **WHEN** a hint is submitted that contains the definition's value
- **THEN** the system rejects the hint

### Requirement: Metadata is per definition

Metadata SHALL be attached to an individual definition, so the same key defined in several scopes MAY carry different metadata.

#### Scenario: Metadata is per definition

- **WHEN** the same key is defined in two scopes with different types or hints
- **THEN** each definition keeps its own metadata

### Requirement: Type set is closed

A type outside the closed set SHALL be rejected.

#### Scenario: Unknown type rejected

- **WHEN** a definition is stored with a type outside the closed set
- **THEN** the system rejects the type

### Requirement: Configuration values

The system SHALL allow a definition to be marked non-sensitive. A non-sensitive value MUST be stored unencrypted, MUST NOT be redacted from captured output, and SHALL be readable by the agent-facing Tools. The type SHALL constrain sensitivity: `token` and `password` definitions MUST be sensitive, while `url` and `host` MAY default to non-sensitive.

#### Scenario: Non-sensitive value is not redacted

- **WHEN** a non-sensitive value appears in captured command output
- **THEN** the system leaves it unchanged

#### Scenario: Sensitive type cannot be non-sensitive

- **WHEN** a definition is submitted as type `token` or `password` and non-sensitive
- **THEN** the system rejects it

#### Scenario: Marking a value non-sensitive is explicit

- **WHEN** a value is stored without specifying sensitivity
- **THEN** it is stored as sensitive and encrypted

#### Scenario: Type may suggest a non-sensitive default

- **WHEN** a definition is submitted with type `url` and no sensitivity
- **THEN** the system MAY store it as non-sensitive, as long as the choice is explicit and visible to the user

### Requirement: Project browser-open capability

The vault SHALL store a per-project boolean capability `allow_open` that controls whether the MCP `open_in_browser` Tool may open a URL for that project. A newly created project SHALL default `allow_open` to disabled. The capability SHALL be readable and writable independently of `allow_execute`. Existing vaults SHALL be migrated so that every existing project has `allow_open` disabled.

#### Scenario: New project defaults disabled

- **WHEN** a project is created without specifying `allow_open`
- **THEN** its `allow_open` is disabled

#### Scenario: Capability is independent of execution

- **WHEN** `allow_execute` is enabled for a project and `allow_open` is not changed
- **THEN** `allow_open` remains in its previous state

#### Scenario: Existing projects migrate disabled

- **WHEN** a vault created before this capability existed is opened by a newer version
- **THEN** every existing project has `allow_open` disabled

### Requirement: Schema version compatibility

The vault SHALL persist a schema version and the system SHALL read it when opening the vault. When the stored version is greater than the version supported by the running binary, the system MUST refuse to open the vault, MUST NOT modify any part of it (including the stored version), and SHALL report an actionable error that states the vault's version, the highest supported version, and that the vault was not modified.

#### Scenario: Opening a newer vault is refused untouched

- **WHEN** a vault whose stored schema version is greater than the running binary supports is opened
- **THEN** the system fails with an error naming both versions and stating the vault was not modified
- **AND** the stored schema version and every table are unchanged

#### Scenario: Opening a current vault succeeds

- **WHEN** a vault whose stored schema version equals the version supported by the binary is opened
- **THEN** the system opens it normally without applying any migration

#### Scenario: Opening an older vault migrates it

- **WHEN** a vault whose stored schema version is lower than the version supported by the binary is opened
- **THEN** the system applies the pending migrations so the stored version becomes the supported version

### Requirement: Monotonic schema version

The stored schema version SHALL advance only. The system MUST NOT lower the stored version, including when a vault is opened by a binary whose supported version is lower than the vault's stored version.

#### Scenario: Refused open does not lower the marker

- **WHEN** a newer vault is opened by an older binary and the open is refused
- **THEN** the stored schema version remains the higher value

#### Scenario: Successful migration records the supported version

- **WHEN** migrations complete successfully
- **THEN** the stored schema version equals the version supported by the binary

### Requirement: Automatic pre-migration snapshot

Before applying any schema change to a vault that is older than the binary supports, the system SHALL create a consistent copy of the vault beside it, without requiring a passphrase, preserving the encrypted values exactly. The snapshot SHALL NOT be taken for a newly created vault nor for a vault already at the supported version, and an existing snapshot for the same source version MUST NOT be overwritten.

#### Scenario: Upgrade creates a restorable snapshot

- **WHEN** a vault older than the binary is migrated
- **THEN** a snapshot of the vault as it was before the migration is written beside it
- **AND** restoring that snapshot reproduces the pre-migration vault

#### Scenario: Fresh vault does not snapshot

- **WHEN** the vault is created for the first time
- **THEN** no snapshot is written

#### Scenario: Current vault does not snapshot

- **WHEN** the vault is already at the supported version
- **THEN** no snapshot is written

#### Scenario: Existing snapshot is preserved

- **WHEN** a snapshot for the same source version already exists before an upgrade
- **THEN** the existing snapshot is left unchanged

### Requirement: Unattended migration

Migration SHALL proceed without interactive input, so that it completes in a headless, non-interactive context.

#### Scenario: Headless upgrade

- **WHEN** a vault older than the binary is opened with no terminal attached
- **THEN** the migration completes without prompting for input

### Requirement: Bounded migration resources

Creating the pre-migration snapshot MUST NOT load the entire vault into process memory; the snapshot SHALL be produced by the storage engine so that peak memory does not grow with the size of the vault.

#### Scenario: Large vault snapshot memory is bounded

- **WHEN** a large vault is migrated
- **THEN** the memory allocated for the snapshot does not scale with the vault size

### Requirement: Forward-only migration with recovery

Migration SHALL be forward-only and the system SHALL NOT attempt an in-place downgrade. A pre-migration snapshot SHALL be a complete copy of the vault as it was before that upgrade, so an unwanted upgrade can be reversed by restoring it.

#### Scenario: Downgrade uses the snapshot

- **WHEN** a vault has been migrated and the previous behavior is required
- **THEN** restoring the pre-migration snapshot over the vault reproduces the pre-migration behavior without the system performing a reverse migration

### Requirement: In-place definition update

The system SHALL update an existing secret definition in place. An update SHALL NOT change the definition's scope or key, and SHALL preserve its creation time while advancing its modification time. When the caller supplies a new value, the definition SHALL take that value; when the caller omits it, the stored value SHALL be preserved. A sensitive value SHALL be re-encrypted with a fresh nonce on every update.

#### Scenario: Value replacement preserves identity

- **WHEN** an existing definition's value is updated
- **THEN** the definition holds the new value
- **AND** its scope and key are unchanged
- **AND** its creation time is unchanged while its modification time advances

#### Scenario: Omitted value is preserved

- **WHEN** only metadata is updated on an existing definition
- **THEN** the stored value is unchanged

#### Scenario: Sensitive value is re-encrypted

- **WHEN** a sensitive definition is updated, even with the same plaintext
- **THEN** its stored ciphertext differs from the ciphertext before the update

#### Scenario: Non-sensitive value stays cleartext

- **WHEN** a non-sensitive definition's value is updated
- **THEN** the new value is readable at rest and is not encrypted

#### Scenario: Sensitivity change re-encodes the value

- **WHEN** an update flips a definition between sensitive and non-sensitive
- **THEN** the value is stored in the representation required by the new sensitivity

#### Scenario: Short value is reported

- **WHEN** an updated value is shorter than the redaction threshold
- **THEN** the system reports that the value will not be reliably redacted

### Requirement: Update requires an existing definition

An update SHALL target a definition that already exists in the requested scope. When no definition exists for the key in that scope, the system MUST fail the update as not found and MUST NOT create a definition.

#### Scenario: Missing definition fails

- **WHEN** a value is updated for a key that is not defined in the requested scope
- **THEN** the system reports the definition as not found
- **AND** no definition is created

#### Scenario: Broader scope is not edited

- **WHEN** a key resolves only from a broader scope and an update targets a narrower scope
- **THEN** the update fails as not found and the broader definition is unchanged

### Requirement: Hint validation on update

When an update supplies or preserves a hint, the system SHALL validate that hint against the effective updated value and MUST reject an update whose hint contains that value.

#### Scenario: Hint containing the new value is rejected

- **WHEN** an update supplies a hint that contains the new value
- **THEN** the system rejects the update and stores nothing

#### Scenario: Preserved hint collides with the new value

- **WHEN** an update changes only the value and the preserved hint contains the new value
- **THEN** the system rejects the update and stores nothing
