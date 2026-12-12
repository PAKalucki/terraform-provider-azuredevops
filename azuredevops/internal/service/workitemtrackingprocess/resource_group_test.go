//go:build (all || resource_workitemtrackingprocess || resource_workitemtrackingprocess_group) && !exclude_resource_workitemtrackingprocess
// +build all resource_workitemtrackingprocess resource_workitemtrackingprocess_group
// +build !exclude_resource_workitemtrackingprocess

package workitemtrackingprocess

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/workitemtrackingprocess"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func init() {
	// Disable retry delays in unit tests
	retryMinTimeout = 0
}

func getGroupResourceData(t *testing.T, input map[string]any) *schema.ResourceData {
	r := ResourceGroup()
	return schema.TestResourceDataRaw(t, r.Schema, input)
}

func createProcessWorkItemTypeWithGroup(witRefName, pageId, sectionId string, group workitemtrackingprocess.Group) *workitemtrackingprocess.ProcessWorkItemType {
	return &workitemtrackingprocess.ProcessWorkItemType{
		ReferenceName: &witRefName,
		Layout: &workitemtrackingprocess.FormLayout{
			Pages: &[]workitemtrackingprocess.Page{
				{
					Id: &pageId,
					Sections: &[]workitemtrackingprocess.Section{
						{
							Id: &sectionId,
							Groups: &[]workitemtrackingprocess.Group{
								group,
							},
						},
					},
				},
			},
		},
	}
}

func TestGroup_Create_Successful(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockClient := azdosdkmocks.NewMockWorkitemtrackingprocessClient(ctrl)
	clients := &client.AggregatedClient{WorkItemTrackingProcessClient: mockClient, Ctx: context.Background()}

	processId := uuid.New()
	witRefName := "MyNewAgileProcess.MyWorkItemType"
	pageId := "page-1"
	sectionId := "section-1"
	groupId := "group-1"
	label := "My Group"
	order := 0
	visible := true

	control1Id := "System.Title"
	control1Label := "Title"
	control1Order := 0
	control1Visible := true
	control1ReadOnly := false
	control1Inherited := false
	control1Overridden := true
	control1ControlType := "FieldControl"
	control1Metadata := "metadata1"
	control1Watermark := "Enter title"

	control2Id := "System.Description"
	control2Label := "Description"
	control2Order := 1
	control2Visible := false
	control2ReadOnly := true
	control2Inherited := true
	control2Overridden := false
	control2ControlType := "HtmlFieldControl"
	control2Metadata := "metadata2"
	control2Watermark := "Enter description"

	returnGroup := &workitemtrackingprocess.Group{
		Id:      &groupId,
		Label:   &label,
		Order:   &order,
		Visible: &visible,
		Controls: &[]workitemtrackingprocess.Control{
			{
				Id:          &control1Id,
				Label:       &control1Label,
				Order:       &control1Order,
				Visible:     &control1Visible,
				ReadOnly:    &control1ReadOnly,
				Inherited:   &control1Inherited,
				Overridden:  &control1Overridden,
				ControlType: &control1ControlType,
				Metadata:    &control1Metadata,
				Watermark:   &control1Watermark,
			},
			{
				Id:          &control2Id,
				Label:       &control2Label,
				Order:       &control2Order,
				Visible:     &control2Visible,
				ReadOnly:    &control2ReadOnly,
				Inherited:   &control2Inherited,
				Overridden:  &control2Overridden,
				ControlType: &control2ControlType,
				Metadata:    &control2Metadata,
				Watermark:   &control2Watermark,
			},
		},
	}

	mockClient.EXPECT().AddGroup(clients.Ctx, gomock.Any()).DoAndReturn(
		func(ctx context.Context, args workitemtrackingprocess.AddGroupArgs) (*workitemtrackingprocess.Group, error) {
			assert.Equal(t, processId, *args.ProcessId)
			assert.Equal(t, witRefName, *args.WitRefName)
			assert.Equal(t, pageId, *args.PageId)
			assert.Equal(t, sectionId, *args.SectionId)
			assert.Equal(t, label, *args.Group.Label)
			assert.Equal(t, order, *args.Group.Order)
			assert.Equal(t, visible, *args.Group.Visible)

			assert.NotNil(t, args.Group.Controls)
			assert.Len(t, *args.Group.Controls, 2)
			assert.Equal(t, 0, *(*args.Group.Controls)[0].Order)
			assert.Equal(t, 1, *(*args.Group.Controls)[1].Order)

			return returnGroup, nil
		},
	).Times(1)

	returnWorkItemType := createProcessWorkItemTypeWithGroup(witRefName, pageId, sectionId, *returnGroup)

	mockClient.EXPECT().GetProcessWorkItemType(clients.Ctx, gomock.Any()).DoAndReturn(
		func(ctx context.Context, args workitemtrackingprocess.GetProcessWorkItemTypeArgs) (*workitemtrackingprocess.ProcessWorkItemType, error) {
			assert.Equal(t, workitemtrackingprocess.GetWorkItemTypeExpandValues.Layout, *args.Expand)
			assert.Equal(t, processId, *args.ProcessId)
			assert.Equal(t, witRefName, *args.WitRefName)

			return returnWorkItemType, nil
		},
	).Times(4)

	d := getGroupResourceData(t, map[string]any{
		"process_id":                    processId.String(),
		"work_item_type_reference_name": witRefName,
		"page_id":                       pageId,
		"section_id":                    sectionId,
		"label":                         label,
		"order":                         order,
		"visible":                       visible,
		"control": []any{
			map[string]any{
				"id":    control1Id,
				"label": control1Label,
			},
			map[string]any{
				"id":    control2Id,
				"label": control2Label,
			},
		},
	})

	diags := createResourceGroup(context.Background(), d, clients)
	assert.Empty(t, diags)

	expectedGroup := map[string]string{
		"process_id":                    processId.String(),
		"work_item_type_reference_name": witRefName,
		"page_id":                       pageId,
		"section_id":                    sectionId,
		"label":                         label,
		"order":                         strconv.Itoa(order),
		"visible":                       strconv.FormatBool(visible),
		"id":                            groupId,
		"control.#":                     "2",
		"control.0.id":                  control1Id,
		"control.0.label":               control1Label,
		"control.0.order":               strconv.Itoa(control1Order),
		"control.0.visible":             strconv.FormatBool(control1Visible),
		"control.0.read_only":           strconv.FormatBool(control1ReadOnly),
		"control.0.inherited":           strconv.FormatBool(control1Inherited),
		"control.0.overridden":          strconv.FormatBool(control1Overridden),
		"control.0.is_contribution":     "false",
		"control.0.control_type":        control1ControlType,
		"control.0.metadata":            control1Metadata,
		"control.0.watermark":           control1Watermark,
		"control.0.contribution.#":      "0",
		"control.1.id":                  control2Id,
		"control.1.label":               control2Label,
		"control.1.order":               strconv.Itoa(control2Order),
		"control.1.visible":             strconv.FormatBool(control2Visible),
		"control.1.read_only":           strconv.FormatBool(control2ReadOnly),
		"control.1.inherited":           strconv.FormatBool(control2Inherited),
		"control.1.overridden":          strconv.FormatBool(control2Overridden),
		"control.1.is_contribution":     "false",
		"control.1.control_type":        control2ControlType,
		"control.1.metadata":            control2Metadata,
		"control.1.watermark":           control2Watermark,
		"control.1.contribution.#":      "0",
	}
	diffOptions := []cmp.Option{
		cmpopts.EquateEmpty(),
	}
	if diff := cmp.Diff(expectedGroup, d.State().Attributes, diffOptions...); diff != "" {
		t.Errorf("Resource data attributes mismatch (-want +got):\n%s", diff)
	}
}

func TestGroup_Delete_Successful(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockClient := azdosdkmocks.NewMockWorkitemtrackingprocessClient(ctrl)
	clients := &client.AggregatedClient{WorkItemTrackingProcessClient: mockClient, Ctx: context.Background()}

	processId := uuid.New()
	witRefName := "MyNewAgileProcess.MyWorkItemType"
	pageId := "page-1"
	sectionId := "section-1"
	groupId := "group-1"

	mockClient.EXPECT().RemoveGroup(clients.Ctx, gomock.Any()).DoAndReturn(
		func(ctx context.Context, args workitemtrackingprocess.RemoveGroupArgs) error {
			assert.Equal(t, processId, *args.ProcessId)
			assert.Equal(t, witRefName, *args.WitRefName)
			assert.Equal(t, pageId, *args.PageId)
			assert.Equal(t, sectionId, *args.SectionId)
			assert.Equal(t, groupId, *args.GroupId)
			return nil
		},
	).Times(1)

	d := getGroupResourceData(t, map[string]any{
		"process_id":                    processId.String(),
		"work_item_type_reference_name": witRefName,
		"page_id":                       pageId,
		"section_id":                    sectionId,
		"label":                         "My Group",
	})
	d.SetId(groupId)

	diags := deleteResourceGroup(context.Background(), d, clients)

	assert.Empty(t, diags)
}

func TestGroup_Read_Successful(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockClient := azdosdkmocks.NewMockWorkitemtrackingprocessClient(ctrl)
	clients := &client.AggregatedClient{WorkItemTrackingProcessClient: mockClient, Ctx: context.Background()}

	processId := uuid.New()
	witRefName := "MyNewAgileProcess.MyWorkItemType"
	pageId := "page-1"
	sectionId := "section-1"
	groupId := "group-1"
	label := "My Group"
	order := 1
	visible := true

	returnGroup := workitemtrackingprocess.Group{
		Id:      &groupId,
		Label:   &label,
		Order:   &order,
		Visible: &visible,
	}
	returnWorkItemType := createProcessWorkItemTypeWithGroup(witRefName, pageId, sectionId, returnGroup)

	mockClient.EXPECT().GetProcessWorkItemType(clients.Ctx, gomock.Any()).DoAndReturn(
		func(ctx context.Context, args workitemtrackingprocess.GetProcessWorkItemTypeArgs) (*workitemtrackingprocess.ProcessWorkItemType, error) {
			assert.Equal(t, workitemtrackingprocess.GetWorkItemTypeExpandValues.Layout, *args.Expand)
			assert.Equal(t, processId, *args.ProcessId)
			assert.Equal(t, witRefName, *args.WitRefName)

			return returnWorkItemType, nil
		},
	).Times(1)

	d := getGroupResourceData(t, map[string]any{
		"process_id":                    processId.String(),
		"work_item_type_reference_name": witRefName,
		"page_id":                       pageId,
		"section_id":                    sectionId,
		"label":                         label,
	})
	d.SetId(groupId)

	diags := readResourceGroup(context.Background(), d, clients)
	assert.Empty(t, diags)

	expectedGroup := map[string]string{
		"process_id":                    processId.String(),
		"work_item_type_reference_name": witRefName,
		"page_id":                       pageId,
		"section_id":                    sectionId,
		"label":                         label,
		"order":                         strconv.Itoa(order),
		"visible":                       strconv.FormatBool(visible),
		"id":                            groupId,
	}
	diffOptions := []cmp.Option{
		cmpopts.EquateEmpty(),
	}
	if diff := cmp.Diff(expectedGroup, d.State().Attributes, diffOptions...); diff != "" {
		t.Errorf("Resource data attributes mismatch (-want +got):\n%s", diff)
	}
}

func TestGroup_FindGroupById(t *testing.T) {
	groupId := "target-group"
	pageId1 := "page-1"
	pageId2 := "page-2"
	sectionId1 := "section-1"
	sectionId2 := "section-2"

	tests := []struct {
		name     string
		layout   *workitemtrackingprocess.FormLayout
		groupId  string
		expected bool
	}{
		{
			name: "found in first page first section",
			layout: &workitemtrackingprocess.FormLayout{
				Pages: &[]workitemtrackingprocess.Page{
					{
						Id: &pageId1,
						Sections: &[]workitemtrackingprocess.Section{
							{
								Id: &sectionId1,
								Groups: &[]workitemtrackingprocess.Group{
									{Id: &groupId},
								},
							},
						},
					},
				},
			},
			groupId:  groupId,
			expected: true,
		},
		{
			name: "found in second page",
			layout: &workitemtrackingprocess.FormLayout{
				Pages: &[]workitemtrackingprocess.Page{
					{
						Id: &pageId1,
						Sections: &[]workitemtrackingprocess.Section{
							{
								Id:     &sectionId1,
								Groups: &[]workitemtrackingprocess.Group{},
							},
						},
					},
					{
						Id: &pageId2,
						Sections: &[]workitemtrackingprocess.Section{
							{
								Id: &sectionId2,
								Groups: &[]workitemtrackingprocess.Group{
									{Id: &groupId},
								},
							},
						},
					},
				},
			},
			groupId:  groupId,
			expected: true,
		},
		{
			name: "found among multiple groups",
			layout: &workitemtrackingprocess.FormLayout{
				Pages: &[]workitemtrackingprocess.Page{
					{
						Id: &pageId1,
						Sections: &[]workitemtrackingprocess.Section{
							{
								Id: &sectionId1,
								Groups: &[]workitemtrackingprocess.Group{
									{Id: converter.String("other-1")},
									{Id: converter.String("other-2")},
									{Id: &groupId},
									{Id: converter.String("other-3")},
								},
							},
						},
					},
				},
			},
			groupId:  groupId,
			expected: true,
		},
		{
			name: "not found",
			layout: &workitemtrackingprocess.FormLayout{
				Pages: &[]workitemtrackingprocess.Page{
					{
						Id: &pageId1,
						Sections: &[]workitemtrackingprocess.Section{
							{
								Id: &sectionId1,
								Groups: &[]workitemtrackingprocess.Group{
									{Id: converter.String("other-group")},
								},
							},
						},
					},
				},
			},
			groupId:  "nonexistent",
			expected: false,
		},
		{
			name:     "nil layout",
			layout:   nil,
			groupId:  groupId,
			expected: false,
		},
		{
			name: "nil pages",
			layout: &workitemtrackingprocess.FormLayout{
				Pages: nil,
			},
			groupId:  groupId,
			expected: false,
		},
		{
			name: "empty pages",
			layout: &workitemtrackingprocess.FormLayout{
				Pages: &[]workitemtrackingprocess.Page{},
			},
			groupId:  groupId,
			expected: false,
		},
		{
			name: "nil sections",
			layout: &workitemtrackingprocess.FormLayout{
				Pages: &[]workitemtrackingprocess.Page{
					{
						Id:       &pageId1,
						Sections: nil,
					},
				},
			},
			groupId:  groupId,
			expected: false,
		},
		{
			name: "nil groups",
			layout: &workitemtrackingprocess.FormLayout{
				Pages: &[]workitemtrackingprocess.Page{
					{
						Id: &pageId1,
						Sections: &[]workitemtrackingprocess.Section{
							{
								Id:     &sectionId1,
								Groups: nil,
							},
						},
					},
				},
			},
			groupId:  groupId,
			expected: false,
		},
		{
			name: "group with nil id",
			layout: &workitemtrackingprocess.FormLayout{
				Pages: &[]workitemtrackingprocess.Page{
					{
						Id: &pageId1,
						Sections: &[]workitemtrackingprocess.Section{
							{
								Id: &sectionId1,
								Groups: &[]workitemtrackingprocess.Group{
									{Id: nil},
								},
							},
						},
					},
				},
			},
			groupId:  groupId,
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := findGroupById(tt.layout, tt.groupId)
			if tt.expected {
				assert.NotNil(t, result, "expected to find group")
				assert.Equal(t, tt.groupId, *result.Id)
			} else {
				assert.Nil(t, result, "expected not to find group")
			}
		})
	}
}

func TestGroup_Import(t *testing.T) {
	tests := []struct {
		name                          string
		importId                      string
		expectError                   bool
		errorContains                 string
		expectedProcessId             string
		expectedWorkItemTypeReference string
		expectedPageId                string
		expectedSectionId             string
		expectedGroupId               string
	}{
		{
			name:                          "valid import id",
			importId:                      "00000000-0000-0000-0000-000000000001/MyProcess.MyWorkItemType/page-1/section-1/group-1",
			expectError:                   false,
			expectedProcessId:             "00000000-0000-0000-0000-000000000001",
			expectedWorkItemTypeReference: "MyProcess.MyWorkItemType",
			expectedPageId:                "page-1",
			expectedSectionId:             "section-1",
			expectedGroupId:               "group-1",
		},
		{
			name:          "missing parts",
			importId:      "process-id/wit-ref-name/page-id",
			expectError:   true,
			errorContains: "invalid import ID format",
		},
		{
			name:          "too many parts",
			importId:      "process-id/wit-ref-name/page-id/section-id/group-id/extra",
			expectError:   true,
			errorContains: "invalid import ID format",
		},
		{
			name:          "empty string",
			importId:      "",
			expectError:   true,
			errorContains: "invalid import ID format",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			d := getGroupResourceData(t, map[string]any{})
			d.SetId(testCase.importId)

			result, err := importResourceGroup(context.Background(), d, nil)

			if testCase.expectError {
				assert.Error(t, err)
				assert.Contains(t, err.Error(), testCase.errorContains)
				assert.Nil(t, result)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, result)
				assert.Len(t, result, 1)
				assert.Equal(t, testCase.expectedProcessId, d.Get("process_id"))
				assert.Equal(t, testCase.expectedWorkItemTypeReference, d.Get("work_item_type_reference_name"))
				assert.Equal(t, testCase.expectedPageId, d.Get("page_id"))
				assert.Equal(t, testCase.expectedSectionId, d.Get("section_id"))
				assert.Equal(t, testCase.expectedGroupId, d.Id())
			}
		})
	}
}

func TestGroup_Update_Successful(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockClient := azdosdkmocks.NewMockWorkitemtrackingprocessClient(ctrl)
	clients := &client.AggregatedClient{WorkItemTrackingProcessClient: mockClient, Ctx: context.Background()}

	processId := uuid.New()
	witRefName := "MyNewAgileProcess.MyWorkItemType"
	pageId := "page-1"
	sectionId := "section-1"
	groupId := "group-1"
	label := "My Group"
	order := 1
	visible := true

	returnGroup := &workitemtrackingprocess.Group{
		Id:      &groupId,
		Label:   &label,
		Order:   &order,
		Visible: &visible,
	}

	// TestResourceDataRaw treats all fields as changed, so HasChange will return true
	// This means MoveGroupToPage will be called even though we're not actually moving
	// MoveGroupToPage also updates the group, so UpdateGroup is not called
	mockClient.EXPECT().MoveGroupToPage(clients.Ctx, gomock.Any()).DoAndReturn(
		func(ctx context.Context, args workitemtrackingprocess.MoveGroupToPageArgs) (*workitemtrackingprocess.Group, error) {
			assert.Equal(t, processId, *args.ProcessId)
			assert.Equal(t, witRefName, *args.WitRefName)
			assert.Equal(t, pageId, *args.PageId)
			assert.Equal(t, sectionId, *args.SectionId)
			assert.Equal(t, groupId, *args.GroupId)
			assert.Equal(t, label, *args.Group.Label)
			assert.Equal(t, order, *args.Group.Order)
			assert.Equal(t, visible, *args.Group.Visible)
			return returnGroup, nil
		},
	).Times(1)

	returnWorkItemType := createProcessWorkItemTypeWithGroup(witRefName, pageId, sectionId, *returnGroup)

	mockClient.EXPECT().GetProcessWorkItemType(clients.Ctx, gomock.Any()).DoAndReturn(
		func(ctx context.Context, args workitemtrackingprocess.GetProcessWorkItemTypeArgs) (*workitemtrackingprocess.ProcessWorkItemType, error) {
			assert.Equal(t, workitemtrackingprocess.GetWorkItemTypeExpandValues.Layout, *args.Expand)
			assert.Equal(t, processId, *args.ProcessId)
			assert.Equal(t, witRefName, *args.WitRefName)

			return returnWorkItemType, nil
		},
	).Times(1)

	d := getGroupResourceData(t, map[string]any{
		"process_id":                    processId.String(),
		"work_item_type_reference_name": witRefName,
		"page_id":                       pageId,
		"section_id":                    sectionId,
		"label":                         label,
		"order":                         order,
		"visible":                       visible,
	})
	d.SetId(groupId)

	diags := updateResourceGroup(context.Background(), d, clients)
	assert.Empty(t, diags)

	expectedGroup := map[string]string{
		"process_id":                    processId.String(),
		"work_item_type_reference_name": witRefName,
		"page_id":                       pageId,
		"section_id":                    sectionId,
		"label":                         label,
		"order":                         strconv.Itoa(order),
		"visible":                       strconv.FormatBool(visible),
		"id":                            groupId,
	}
	diffOptions := []cmp.Option{
		cmpopts.EquateEmpty(),
	}
	if diff := cmp.Diff(expectedGroup, d.State().Attributes, diffOptions...); diff != "" {
		t.Errorf("Resource data attributes mismatch (-want +got):\n%s", diff)
	}
}

func TestGroupInlineControlUpdates(t *testing.T) {
	for _, tc := range []struct {
		name                                       string
		move, updateGroup, changeList, changeLabel bool
	}{
		{"control label only", false, false, false, true},
		{"add edit remove", false, true, true, true},
		{"move and change controls", true, true, true, true},
		{"independently managed controls", false, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := azdosdkmocks.NewMockWorkitemtrackingprocessClient(gomock.NewController(t))
			clients := &client.AggregatedClient{WorkItemTrackingProcessClient: api}
			config := map[string]any{
				"process_id":                    uuid.NewString(),
				"work_item_type_reference_name": "Test.Bug",
				"page_id":                       "page",
				"section_id":                    "section",
				"label":                         "Old",
				"control":                       []any{map[string]any{"id": "System.Title", "label": "Original"}, map[string]any{"id": "Other"}},
			}
			r := ResourceGroup()
			d := getGroupResourceData(t, config)
			d.SetId("group")
			state := d.State()
			prior, err := expandGroupControls(d.Get("control").([]any))
			require.NoError(t, err)
			remote := workitemtrackingprocess.Group{
				Id: converter.String("group"), Label: converter.String("Old"), Visible: converter.Bool(true),
				Controls: &prior,
			}
			if tc.updateGroup {
				config["label"] = "Updated"
				remote.Label = converter.String("Updated")
				if tc.move {
					config["section_id"] = "destination"
					api.EXPECT().MoveGroupToPage(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, args workitemtrackingprocess.MoveGroupToPageArgs) (*workitemtrackingprocess.Group, error) {
						assert.Equal(t, "destination", *args.SectionId)
						assert.Nil(t, args.Group.Controls)
						assert.Equal(t, "Updated", *args.Group.Label)
						return &remote, nil
					})
				} else {
					api.EXPECT().UpdateGroup(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, args workitemtrackingprocess.UpdateGroupArgs) (*workitemtrackingprocess.Group, error) {
						assert.Nil(t, args.Group.Controls)
						assert.Equal(t, "Updated", *args.Group.Label)
						return &remote, nil
					})
				}
			}

			if !tc.changeLabel {
				// Independently managed controls must not be sent on a label edit.
				delete(config, "control")
			} else {
				title := map[string]any{"id": "System.Title", "label": "New title"}
				config["control"] = []any{title, map[string]any{"id": "Other"}}
				if tc.changeList {
					title["visible"], title["read_only"] = false, true
					title["metadata"], title["watermark"] = "help", "Hint"
					config["control"] = []any{
						map[string]any{"id": "Added", "is_contribution": true, "contribution": []any{map[string]any{"contribution_id": "extension", "height": 40}}},
						title,
					}
					api.EXPECT().CreateControlInGroup(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, args workitemtrackingprocess.CreateControlInGroupArgs) (*workitemtrackingprocess.Control, error) {
						assert.Equal(t, "group", *args.GroupId)
						assert.Equal(t, "Added", *args.Control.Id)
						assert.Equal(t, 0, *args.Control.Order)
						assert.Equal(t, "extension", *args.Control.Contribution.ContributionId)
						added := *args.Control
						added.Visible = nil // server omits the default
						*remote.Controls = append(*remote.Controls, added)
						return &added, nil
					})
					api.EXPECT().RemoveControlFromGroup(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, args workitemtrackingprocess.RemoveControlFromGroupArgs) error {
						assert.Equal(t, "group", *args.GroupId)
						assert.Equal(t, "Other", *args.ControlId)
						*remote.Controls = append((*remote.Controls)[:1], (*remote.Controls)[2:]...)
						return nil
					})
				}
				api.EXPECT().UpdateControl(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, args workitemtrackingprocess.UpdateControlArgs) (*workitemtrackingprocess.Control, error) {
					assert.Equal(t, "group", *args.GroupId)
					assert.Equal(t, "System.Title", *args.ControlId)
					assert.Nil(t, args.Control.Id)
					assert.Equal(t, "New title", *args.Control.Label)
					if tc.changeList {
						assert.Equal(t, 1, *args.Control.Order)
						assert.False(t, *args.Control.Visible)
						assert.True(t, *args.Control.ReadOnly)
						assert.Equal(t, "help", *args.Control.Metadata)
						assert.Equal(t, "Hint", *args.Control.Watermark)
					}
					updated := *args.Control
					updated.Id = args.ControlId
					(*remote.Controls)[0] = updated
					return &updated, nil
				})
			}
			api.EXPECT().GetProcessWorkItemType(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, args workitemtrackingprocess.GetProcessWorkItemTypeArgs) (*workitemtrackingprocess.ProcessWorkItemType, error) {
				return createProcessWorkItemTypeWithGroup("Test.Bug", "page", config["section_id"].(string), remote), nil
			})
			diff, err := r.Diff(t.Context(), state, terraform.NewResourceConfigRaw(config), clients)
			require.NoError(t, err)
			result, diags := r.Apply(t.Context(), state, diff, clients)
			require.Empty(t, diags)
			if tc.changeList {
				require.Equal(t, "Added", result.Attributes["control.0.id"])
				require.Equal(t, "true", result.Attributes["control.0.visible"])
			}
			next, err := r.Diff(t.Context(), result, terraform.NewResourceConfigRaw(config), clients)
			require.NoError(t, err)
			require.True(t, next.Empty(), "unexpected diff %v", next)
		})
	}
}

func TestGroupRefreshClearsRemovedControls(t *testing.T) {
	for _, controls := range []*[]workitemtrackingprocess.Control{nil, {}} {
		api := azdosdkmocks.NewMockWorkitemtrackingprocessClient(gomock.NewController(t))
		clients := &client.AggregatedClient{WorkItemTrackingProcessClient: api}
		d := getGroupResourceData(t, map[string]any{"process_id": uuid.NewString(), "control": []any{map[string]any{"id": "Stale"}}})
		d.SetId("group")
		remote := workitemtrackingprocess.Group{Id: converter.String("group"), Controls: controls}
		api.EXPECT().GetProcessWorkItemType(gomock.Any(), gomock.Any()).Return(createProcessWorkItemTypeWithGroup("Test.Bug", "page", "section", remote), nil)
		require.Empty(t, readResourceGroup(t.Context(), d, clients))
		require.Empty(t, d.Get("control"))
	}
}

func TestGroupPartialInlineControlState(t *testing.T) {
	controls, err := expandGroupControls([]any{map[string]any{"id": "System.Title", "watermark": nil}})
	require.NoError(t, err)
	require.Equal(t, "", *controls[0].Label)
	require.Equal(t, "", *controls[0].Metadata)
	require.Equal(t, "", *controls[0].Watermark)
	require.True(t, *controls[0].Visible)
	require.False(t, *controls[0].ReadOnly)
	_, err = expandGroupControls([]any{nil})
	require.Error(t, err)
	_, err = expandGroupControls([]any{map[string]any{"id": "Duplicate"}, map[string]any{"id": "Duplicate"}})
	require.Error(t, err)
}

func TestGroupRejectedAdditionLeavesExistingControls(t *testing.T) {
	api := azdosdkmocks.NewMockWorkitemtrackingprocessClient(gomock.NewController(t))
	clients := &client.AggregatedClient{WorkItemTrackingProcessClient: api}
	config := map[string]any{
		"process_id":                    uuid.NewString(),
		"work_item_type_reference_name": "Test.Bug",
		"page_id":                       "page",
		"section_id":                    "section",
		"label":                         "Group",
		"control":                       []any{map[string]any{"id": "Existing"}},
	}
	d := getGroupResourceData(t, config)
	d.SetId("group")
	state := d.State()
	config["control"] = []any{map[string]any{"id": "Unsupported"}}
	r := ResourceGroup()
	diff, err := r.Diff(t.Context(), state, terraform.NewResourceConfigRaw(config), clients)
	require.NoError(t, err)
	// Any removal or group replacement would be an unexpected mock call.
	api.EXPECT().CreateControlInGroup(gomock.Any(), gomock.Any()).Return(nil, errors.New("unsupported control"))
	_, diags := r.Apply(t.Context(), state, diff, clients)
	require.True(t, diags.HasError())
	require.Contains(t, diags[0].Summary, "unsupported control")
}
