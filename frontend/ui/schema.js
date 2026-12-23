const schema={
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$id": "https://github.com/Graphixa/DirectoryDoctor/blob/main/docs/plan.schema.json",
  "title": "DirectoryDoctor plan proposal (draft)",
  "description": "Untrusted interchange proposal. Decision values in imported JSON are not execution authorisation.",
  "type": "object",
  "required": [
    "schemaVersion",
    "id",
    "snapshotId",
    "operations"
  ],
  "additionalProperties": false,
  "properties": {
    "schemaVersion": {
      "const": "0.1"
    },
    "id": {
      "type": "string",
      "minLength": 1
    },
    "snapshotId": {
      "type": "string",
      "minLength": 1
    },
    "operations": {
      "type": "array",
      "items": {
        "type": "object",
        "required": [
          "id",
          "revision",
          "action",
          "targetIds",
          "decision"
        ],
        "additionalProperties": false,
        "properties": {
          "id": {
            "type": "string",
            "minLength": 1
          },
          "revision": {
            "type": "integer",
            "minimum": 1
          },
          "action": {
            "enum": [
              "move",
              "move_selection",
              "rename",
              "archive",
              "create",
              "merge"
            ]
          },
          "targetIds": {
            "type": "array",
            "minItems": 1,
            "uniqueItems": true,
            "items": {
              "type": "string",
              "minLength": 1
            }
          },
          "destinationParentId": {
            "type": "string"
          },
          "newName": {
            "type": "string"
          },
          "expectedRevisions": {
            "type": "object",
            "additionalProperties": {
              "type": "string"
            }
          },
          "choices": {
            "type": "object",
            "additionalProperties": {
              "type": "string"
            }
          },
          "decision": {
            "enum": [
              "pending",
              "approved",
              "rejected",
              "changes_requested"
            ]
          }
        },
        "allOf": [
          {
            "if": {
              "properties": {
                "action": {
                  "const": "rename"
                }
              }
            },
            "then": {
              "required": [
                "newName"
              ]
            },
            "else": {
              "required": [
                "destinationParentId"
              ]
            }
          },
          {
            "if": {
              "properties": {
                "action": {
                  "const": "create"
                }
              }
            },
            "then": {
              "required": [
                "newName"
              ]
            }
          }
        ]
      }
    }
  }
}

const planningSchema = {
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$id": "https://github.com/Graphixa/DirectoryDoctor/blob/main/docs/plan.v0.2.schema.json",
  "title": "DirectoryDoctor AI plan 0.2",
  "description": "Untrusted interchange proposal. Decision values in imported JSON are not execution authorisation.",
  "type": "object",
  "required": [
    "schemaVersion",
    "id",
    "snapshotId",
    "operations"
  ],
  "additionalProperties": false,
  "properties": {
    "schemaVersion": {
      "const": "0.2"
    },
    "id": {
      "type": "string",
      "minLength": 1
    },
    "snapshotId": {
      "type": "string",
      "minLength": 1
    },
    "operations": {
      "type": "array",
      "items": {
        "type": "object",
        "required": [
          "id",
          "revision",
          "action",
          "targetIds",
          "decision"
        ],
        "additionalProperties": false,
        "properties": {
          "id": {
            "type": "string",
            "minLength": 1
          },
          "revision": {
            "type": "integer",
            "minimum": 1
          },
          "action": {
            "enum": [
              "move",
              "move_selection",
              "rename",
              "archive",
              "create",
              "merge"
            ]
          },
          "targetIds": {
            "type": "array",
            "minItems": 1,
            "uniqueItems": true,
            "items": {
              "type": "string",
              "minLength": 1
            }
          },
          "destinationParentId": {
            "type": "string"
          },
          "newName": {
            "type": "string"
          },
          "decision": {
            "const": "pending"
          },
          "reason": {
            "type": "string",
            "maxLength": 500
          },
          "risk": {
            "enum": [
              "low",
              "medium",
              "high"
            ]
          },
          "dependsOn": {
            "type": "array",
            "uniqueItems": true,
            "maxItems": 1,
            "items": {
              "type": "string",
              "minLength": 1
            }
          }
        },
        "allOf": [
          {
            "if": {
              "properties": {
                "action": {
                  "const": "rename"
                }
              }
            },
            "then": {
              "required": [
                "newName"
              ]
            },
            "else": {
              "required": [
                "destinationParentId"
              ]
            }
          },
          {
            "if": {
              "properties": {
                "action": {
                  "const": "create"
                }
              }
            },
            "then": {
              "required": [
                "newName"
              ]
            }
          }
        ]
      }
    }
  }
}
