import { createFieldConfig, FieldConfig } from '@/components/form';

// Project creation fields
export const projectCreationFields: FieldConfig[] = [
  createFieldConfig('name', 'Project Name', 'text', {
    placeholder: 'Enter project name',
    helperText: 'Choose a descriptive name for your project',
  }),
  createFieldConfig('code', 'Project Code', 'text', {
    placeholder: 'Choose project code',
    helperText: 'Choose three letters for the project code - used for test numbers',
  }),
  createFieldConfig('description', 'Description', 'textarea', {
    placeholder: 'Describe your project',
    helperText: 'Provide a detailed description of your project',
  }),
  createFieldConfig('version', 'Version', 'text', {
    placeholder: '1.0.0',
    helperText: 'Project version (e.g., 1.0.0)',
  }),
  createFieldConfig('website_url', 'Website URL', 'url', {
    placeholder: 'https://example.com',
    helperText: 'Optional: Your project website',
  }),
  createFieldConfig('visibility', 'Visibility', 'select', {
    options: [
      { value: 'public', label: 'Public: anyone signed in can view it' },
      { value: 'private', label: 'Private: only members can see it' },
    ],
    defaultValue: 'public',
    helperText: 'Only members can change a project. You can change this later in the project settings.',
  }),

  {
    name: 'environments',
    label: 'Environments',
    type: 'array',
    itemLabel: 'Environment',
    helperText: 'Add one or more environments for this project',
    fields: [
      createFieldConfig('name', 'Environment Name', 'text', {
        placeholder: 'Enter environment name',
        helperText: 'Name of the environment (e.g., Staging, Production)',
      }),
      createFieldConfig('description', 'Description', 'textarea', {
        placeholder: 'Describe the environment',
        helperText: 'Optional: Describe the environment',
      }),
      createFieldConfig('base_url', 'Base URL', 'url', {
        placeholder: 'https://env.example.com',
        helperText: 'Optional: Base URL for this environment',
      }),
    ],
  },

];

// Project update fields
export const projectUpdateFields: FieldConfig[] = [
  createFieldConfig('name', 'Project Name', 'text', {
    placeholder: 'Enter project name',
    helperText: 'Choose a descriptive name for your project',
  }),
  createFieldConfig('description', 'Description', 'textarea', {
    placeholder: 'Describe your project',
    helperText: 'Provide a detailed description of your project',
  }),
  createFieldConfig('version', 'Version', 'text', {
    placeholder: '1.0.0',
    helperText: 'Project version (e.g., 1.0.0)',
  }),
  createFieldConfig('website_url', 'Website URL', 'url', {
    placeholder: 'https://example.com',
    helperText: 'Optional: Your project website',
  }),

  {
    name: 'environments',
    label: 'Environments',
    type: 'array',
    itemLabel: 'Environment',
    helperText: 'Add one or more environments for this project',
    fields: [
      createFieldConfig('name', 'Environment Name', 'text', {
        placeholder: 'Enter environment name',
        helperText: 'Name of the environment (e.g., Staging, Production)',
      }),
      createFieldConfig('description', 'Description', 'textarea', {
        placeholder: 'Describe the environment',
        helperText: 'Optional: Describe the environment',
      }),
      createFieldConfig('base_url', 'Base URL', 'url', {
        placeholder: 'https://env.example.com',
        helperText: 'Optional: Base URL for this environment',
      }),
    ],
  },
];
 
